package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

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

	server := mcp.NewServer(stdio.NewStdioServerTransport())
	client := tg.New(int(appID), appHash, sessionPath)
	defer client.Close()

	exportDir := cmd.String("export-dir")
	if exportDir == "" {
		exportDir = filepath.Join(filepath.Dir(sessionPath), "exports")
	}
	client.SetExportDir(exportDir)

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

	err = server.RegisterTool("tg_me", "Get current telegram account info", client.GetMe)
	if err != nil {
		return fmt.Errorf("register tool: %w", err)
	}

	err = server.RegisterTool("tg_dialogs", "Get list of telegram dialogs (chats, channels, users)", client.GetDialogs)
	if err != nil {
		return fmt.Errorf("register dialogs tool: %w", err)
	}

	err = server.RegisterTool("tg_dialog", "Get messages of telegram dialog. name is the dialog name from tg_dialogs: username, usr[id:hash], cht[id] or chn[id:hash]", client.GetHistory)
	if err != nil {
		return fmt.Errorf("register dialogs tool: %w", err)
	}

	err = server.RegisterTool("tg_send", "Send draft message to dialog", client.SendDraft)
	if err != nil {
		return fmt.Errorf("register dialogs tool: %w", err)
	}

	err = server.RegisterTool("tg_read", "Mark dialog messages as read", client.ReadHistory)
	if err != nil {
		return fmt.Errorf("register read tool: %w", err)
	}

	tools := []struct {
		name, description string
		handler           any
	}{
		{"tg_folders", "List chat folders. With folder set, list the chats explicitly added to that folder", client.GetFolders},
		{"tg_folder_add", "Add dialogs (chats, channels, groups) to a chat folder. Changes the user's folder settings. With create=true, creates the folder if it does not exist", client.AddToFolder},
		{"tg_folder_remove", "Remove dialogs from a chat folder. Changes the user's folder settings. Never deletes the folder itself", client.RemoveFromFolder},
		{"tg_search", "Search messages across all chats or inside one chat; filter by period, sender, chat kind and content type. Read-only", client.Search},
		{"tg_search_chats", "Find public channels, groups, bots and users by name, plus matching chats the user already has. Read-only", client.SearchChats},
		{"tg_export", "Export one chat's messages for a period (default last 24h) to a md, jsonl or csv file in the export folder; returns the file path. Read-only on Telegram", client.Export},
		{"tg_recommended_channels", "Channels similar to a given channel, or channels Telegram recommends for this account when channel is empty. Read-only", client.GetRecommendedChannels},
	}
	for _, t := range tools {
		if err := server.RegisterTool(t.name, t.description, t.handler); err != nil {
			return fmt.Errorf("register %s tool: %w", t.name, err)
		}
	}

	if err := server.Serve(); err != nil {
		return fmt.Errorf("serve: %w", err)
	}

	<-ctx.Done()

	return nil
}
