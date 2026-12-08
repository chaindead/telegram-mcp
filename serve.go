package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/app"
	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/modules/chats"
	"github.com/chaindead/telegram-mcp/internal/modules/messaging"
	"github.com/chaindead/telegram-mcp/internal/modules/realtime"
	"github.com/invopop/jsonschema"

	mcp "github.com/metoro-io/mcp-golang"
	"github.com/metoro-io/mcp-golang/transport/stdio"
	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

func serve(ctx context.Context, cmd *cli.Command) error {
	appID := cmd.Int("app-id")
	appHash := cmd.String("api-hash")
	sessionPath := cmd.String("session")
	dryRun := cmd.Bool("dry")

	if err := requireAPICredentials(cmd); err != nil {
		return err
	}

	if schemaURL := cmd.String("schema-version"); schemaURL != "" {
		jsonschema.Version = schemaURL
	}

	_, err := os.Stat(sessionPath)
	if err != nil {
		return fmt.Errorf("session file not found(%s): %w", sessionPath, err)
	}

	labels, accounts, err := openAccounts(cmd, int(appID), appHash, sessionPath)
	if err != nil {
		return err
	}
	defer func() {
		for _, a := range accounts {
			a.Close()
		}
	}()

	defaultAccount := strings.ToLower(strings.TrimSpace(cmd.String("account")))
	if accounts[defaultAccount] == nil {
		if len(labels) > 1 {
			return fmt.Errorf("TG_ACCOUNT %q is not one of the accounts %s", defaultAccount, strings.Join(labels, ", "))
		}
		defaultAccount = labels[0]
	}

	for _, label := range labels {
		if err := configureAccount(cmd, accounts[label], label, sessionPath, len(labels) > 1, dryRun); err != nil {
			return fmt.Errorf("account %s: %w", label, err)
		}
	}

	if dryRun {
		return dryRunCheck(accounts[defaultAccount])
	}

	exposure, err := kernel.ParseExposure(cmd.String("exposed-tools"))
	if err != nil {
		return err
	}

	all := accounts[defaultAccount].Tools()
	if len(labels) > 1 {
		if all, err = app.MultiAccountTools(labels, accounts, defaultAccount); err != nil {
			return err
		}
	}
	tools, unknown := exposure.Filter(all)
	if len(unknown) > 0 {
		log.Warn().Strs("names", unknown).Msg("TG_EXPOSED_TOOLS names that match no tool")
	}

	server := mcp.NewServer(newAnnotatingTransport(stdio.NewStdioServerTransport(), tools))
	counts := map[string]int{}
	for _, t := range tools {
		if err := server.RegisterTool(t.Name, t.Description, t.Handler); err != nil {
			return fmt.Errorf("register %s tool: %w", t.Name, err)
		}
		counts[t.Tier.String()]++
	}
	log.Info().Strs("accounts", labels).Str("default", defaultAccount).
		Int("read", counts["read"]).Int("write", counts["write"]).Int("destructive", counts["destructive"]).Msg("Tools registered")

	if err := server.Serve(); err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	for _, label := range labels {
		if accountBool(cmd, "events", "TG_EVENTS", label) {
			if !accounts[label].Kernel.IsBot() {
				go accounts[label].Realtime.KeepConnected(ctx)
			}
		}
	}

	<-ctx.Done()

	return nil
}

// openAccounts opens every account of a SQLite session database (or the one
// account of a JSON session file).
func openAccounts(cmd *cli.Command, appID int, appHash, sessionPath string) ([]string, map[string]*app.Account, error) {
	if !kernel.IsSQLitePath(sessionPath) {
		a, err := app.Open(appID, appHash, sessionPath)
		if err != nil {
			return nil, nil, err
		}
		return []string{kernel.DefaultAccount}, map[string]*app.Account{kernel.DefaultAccount: a}, nil
	}

	db, err := kernel.OpenSQLiteDB(sessionPath)
	if err != nil {
		return nil, nil, err
	}
	stored, err := kernel.AccountLabels(db)
	if err != nil {
		return nil, nil, err
	}
	labels := stored
	if only := cleanList(cmd.StringSlice("accounts")); len(only) > 0 {
		have := map[string]bool{}
		for _, l := range stored {
			have[l] = true
		}
		labels = nil
		for _, l := range only {
			l = strings.ToLower(l)
			if !have[l] {
				return nil, nil, fmt.Errorf("TG_ACCOUNTS: no account %q in the session database (have: %s)", l, strings.Join(stored, ", "))
			}
			labels = append(labels, l)
		}
	}
	if len(labels) == 0 {
		return nil, nil, fmt.Errorf("no accounts in %s: log in with telegram-mcp auth --account <label>", sessionPath)
	}

	accounts := map[string]*app.Account{}
	for _, l := range labels {
		a, err := app.OpenAccount(appID, appHash, db, l)
		if err != nil {
			return nil, nil, fmt.Errorf("account %s: %w", l, err)
		}
		accounts[l] = a
	}
	return labels, accounts, nil
}

// accountEnv returns the per-account value of a setting: NAME_<LABEL>
// (label in upper case, - as _), e.g. TG_ALLOW_SEND_BUSINESS.
func accountEnv(env, label string) (string, bool) {
	key := env + "_" + strings.ToUpper(strings.ReplaceAll(label, "-", "_"))
	return os.LookupEnv(key)
}

func accountBool(cmd *cli.Command, flag, env, label string) bool {
	if v, ok := accountEnv(env, label); ok {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		return err == nil && b
	}
	return cmd.Bool(flag)
}

func accountInt(cmd *cli.Command, flag, env, label string) (int, error) {
	if v, ok := accountEnv(env, label); ok {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0, fmt.Errorf("%s_%s: %w", env, strings.ToUpper(label), err)
		}
		return n, nil
	}
	return int(cmd.Int(flag)), nil
}

func accountList(cmd *cli.Command, flag, env, label string) []string {
	if v, ok := accountEnv(env, label); ok {
		return cleanList(strings.Split(v, ","))
	}
	return cleanList(cmd.StringSlice(flag))
}

// configureAccount applies the settings to one account. Each setting can be
// given per account with a _<LABEL> suffix.
func configureAccount(cmd *cli.Command, acc *app.Account, label, sessionPath string, multi, dryRun bool) error {
	maxPerHour, err := accountInt(cmd, "send-max-per-hour", "TG_SEND_MAX_PER_HOUR", label)
	if err != nil {
		return err
	}
	sendPolicy := kernel.DefaultSendPolicy()
	sendPolicy.Enabled = accountBool(cmd, "allow-send", "TG_ALLOW_SEND", label)
	sendPolicy.MaxPerHour = maxPerHour
	sendPolicy.Allow = accountList(cmd, "send-allow", "TG_SEND_ALLOW", label)
	acc.Kernel.SetSendPolicy(sendPolicy)
	if sendPolicy.Enabled {
		log.Info().Str("account", label).Strs("allow", sendPolicy.Allow).Int("max_per_hour", sendPolicy.MaxPerHour).Msg("Sending enabled")
	}

	acc.Bots.SetBotTokens(cmd.StringSlice("bot-tokens"))
	lookups, err := accountInt(cmd, "phone-lookups-per-day", "TG_PHONE_LOOKUPS_PER_DAY", label)
	if err != nil {
		return err
	}
	acc.Contacts.SetPhoneLookupsPerDay(lookups)

	// Downloads and exports of each account go to their own folder when
	// there are several; uploads are shared.
	base := filepath.Dir(sessionPath)
	sub := func(dir string) string {
		if multi {
			return filepath.Join(dir, label)
		}
		return dir
	}
	exportDir := cmd.String("export-dir")
	if exportDir == "" {
		exportDir = filepath.Join(base, "exports")
	}
	acc.Kernel.SetExportDir(sub(exportDir))

	downloadDir := cmd.String("download-dir")
	if downloadDir == "" {
		downloadDir = filepath.Join(base, "downloads")
	}
	acc.Media.SetDownloadDir(sub(downloadDir), int(cmd.Int("download-max-mb")))
	uploadDir := cmd.String("upload-dir")
	if uploadDir == "" {
		uploadDir = filepath.Join(base, "uploads")
	}
	acc.Kernel.SetUploadDir(uploadDir, int(cmd.Int("upload-max-mb")))
	acc.Kernel.SetChatAccess(
		accountList(cmd, "allowed-chats", "TG_ALLOWED_CHATS", label),
		accountList(cmd, "blocked-chats", "TG_BLOCKED_CHATS", label),
	)

	if acc.Kernel.IsBot() {
		log.Info().Str("account", label).Str("bot", "@"+acc.Kernel.Bot.Username).Msg("Bot account: only the tools a bot may use")
	}
	if accountBool(cmd, "events", "TG_EVENTS", label) && acc.Kernel.IsBot() {
		log.Warn().Str("account", label).Msg("TG_EVENTS is ignored for bot accounts")
	} else if accountBool(cmd, "events", "TG_EVENTS", label) && !dryRun {
		feedFile := cmd.String("event-feed-file")
		if feedFile == "" {
			name := "incoming_feed.jsonl"
			if multi {
				name = "incoming_feed." + label + ".jsonl"
			}
			feedFile = filepath.Join(base, name)
		} else if multi {
			feedFile = strings.TrimSuffix(feedFile, filepath.Ext(feedFile)) + "." + label + filepath.Ext(feedFile)
		}
		acc.Realtime.SetFeedFile(feedFile)
		acc.Realtime.EnableEvents(int(cmd.Int("event-log-size")))
		if accountBool(cmd, "event-feed", "TG_EVENT_FEED", label) {
			if _, err := acc.Realtime.EnableIncomingFeed(realtime.EnableFeedArguments{}); err != nil {
				return fmt.Errorf("incoming feed: %w", err)
			}
		}
		log.Info().Str("account", label).Int("log_size", int(cmd.Int("event-log-size"))).Msg("Events enabled")
	}
	return nil
}

func dryRunCheck(acc *app.Account) error {
	answer, err := acc.Account.GetMe(kernel.EmptyArguments{})
	if err != nil {
		return fmt.Errorf("get user: %w", err)
	}

	data, err := json.MarshalIndent(answer, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal: %w", err)
	}

	log.Info().RawJSON("answer", data).Msg("Check GetMe: OK")

	if acc.Kernel.IsBot() {
		return nil // bots have no dialog list or history to read
	}

	answer, err = acc.Chats.GetDialogs(chats.DialogsArguments{Offset: "", OnlyUnread: true})
	if err != nil {
		return fmt.Errorf("get dialogs: %w", err)
	}

	log.Info().RawJSON("answer", []byte(answer.Content[0].TextContent.Text)).Msg("Check GetDialogs: OK")

	// Dry run is read-only on purpose: it never sends, drafts or marks messages as read.
	if name := os.Getenv("TG_TEST_USERNAME"); name != "" {
		answer, err = acc.Messaging.GetHistory(messaging.HistoryArguments{Name: name})
		if err != nil {
			return fmt.Errorf("get history(%s): %w", name, err)
		}

		log.Info().RawJSON("answer", []byte(answer.Content[0].TextContent.Text)).Msg("Check GetHistory: OK")
	}

	return nil
}

// cleanList trims entries and drops empty ones.
func cleanList(in []string) []string {
	var out []string
	for _, s := range in {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}
