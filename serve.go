package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/tg"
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

	if schemaURL := cmd.String("schema-version"); schemaURL != "" {
		jsonschema.Version = schemaURL
	}

	_, err := os.Stat(sessionPath)
	if err != nil {
		return fmt.Errorf("session file not found(%s): %w", sessionPath, err)
	}

	client := tg.New(int(appID), appHash, sessionPath)
	defer client.Close()

	sendPolicy := tg.DefaultSendPolicy()
	sendPolicy.Enabled = cmd.Bool("allow-send")
	sendPolicy.MaxPerHour = int(cmd.Int("send-max-per-hour"))
	sendPolicy.Allow = cleanList(cmd.StringSlice("send-allow"))
	client.SetSendPolicy(sendPolicy)
	if sendPolicy.Enabled {
		log.Info().Strs("allow", sendPolicy.Allow).Int("max_per_hour", sendPolicy.MaxPerHour).Msg("Sending enabled")
	}

	client.SetAccountLabel(cmd.String("account-label"))
	client.SetBotTokens(cmd.StringSlice("bot-tokens"))
	client.SetPhoneLookupsPerDay(int(cmd.Int("phone-lookups-per-day")))

	exportDir := cmd.String("export-dir")
	if exportDir == "" {
		exportDir = filepath.Join(filepath.Dir(sessionPath), "exports")
	}
	client.SetExportDir(exportDir)

	downloadDir := cmd.String("download-dir")
	if downloadDir == "" {
		downloadDir = filepath.Join(filepath.Dir(sessionPath), "downloads")
	}
	client.SetDownloadDir(downloadDir, int(cmd.Int("download-max-mb")))
	uploadDir := cmd.String("upload-dir")
	if uploadDir == "" {
		uploadDir = filepath.Join(filepath.Dir(sessionPath), "uploads")
	}
	client.SetUploadDir(uploadDir, int(cmd.Int("upload-max-mb")))
	client.SetChatAccess(cleanList(cmd.StringSlice("allowed-chats")), cleanList(cmd.StringSlice("blocked-chats")))
	if cmd.Bool("events") && !dryRun {
		feedFile := cmd.String("event-feed-file")
		if feedFile == "" {
			feedFile = filepath.Join(filepath.Dir(sessionPath), "incoming_feed.jsonl")
		}
		client.SetFeedFile(feedFile)
		client.EnableEvents(int(cmd.Int("event-log-size")))
		if cmd.Bool("event-feed") {
			if _, err := client.EnableIncomingFeed(tg.EnableFeedArguments{}); err != nil {
				return fmt.Errorf("incoming feed: %w", err)
			}
		}
		log.Info().Int("log_size", int(cmd.Int("event-log-size"))).Msg("Events enabled")
	}

	if dryRun {
		answer, err := client.GetMe(tg.EmptyArguments{})
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}

		data, err := json.MarshalIndent(answer, "", "  ")
		if err != nil {
			return fmt.Errorf("marshal: %w", err)
		}

		log.Info().RawJSON("answer", data).Msg("Check GetMe: OK")

		answer, err = client.GetDialogs(tg.DialogsArguments{Offset: "", OnlyUnread: true})
		if err != nil {
			return fmt.Errorf("get dialogs: %w", err)
		}

		log.Info().RawJSON("answer", []byte(answer.Content[0].TextContent.Text)).Msg("Check GetDialogs: OK")

		// Dry run is read-only on purpose: it never sends, drafts or marks messages as read.
		if name := os.Getenv("TG_TEST_USERNAME"); name != "" {
			answer, err = client.GetHistory(tg.HistoryArguments{Name: name})
			if err != nil {
				return fmt.Errorf("get history(%s): %w", name, err)
			}

			log.Info().RawJSON("answer", []byte(answer.Content[0].TextContent.Text)).Msg("Check GetHistory: OK")
		}

		return nil
	}

	exposure, err := tg.ParseExposure(cmd.String("exposed-tools"))
	if err != nil {
		return err
	}

	tools, unknown := exposure.Filter(client.Tools())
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
	log.Info().Int("read", counts["read"]).Int("write", counts["write"]).Int("destructive", counts["destructive"]).Msg("Tools registered")

	if err := server.Serve(); err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	if cmd.Bool("events") {
		go client.KeepConnected(ctx)
	}

	<-ctx.Done()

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
