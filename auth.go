package main

import (
	"context"
	"encoding/json"
	"fmt"

	accountmod "github.com/chaindead/telegram-mcp/internal/modules/account"

	"github.com/rs/zerolog/log"
	"github.com/urfave/cli/v3"
)

func authCommand(_ context.Context, cmd *cli.Command) error {
	phone := cmd.String("phone")
	newSession := cmd.Bool("new")
	pass := cmd.String("password")
	appID := cmd.Root().Int("app-id")
	apiHash := cmd.Root().String("api-hash")
	sessionPath := cmd.Root().String("session")
	account := cmd.Root().String("account")

	// API credentials and the phone number are never logged.
	log.Info().
		Str("session", sessionPath).
		Str("account", account).
		Bool("qr", cmd.Bool("qr")).
		Msg("Authenticate with Telegram")

	var err error
	switch {
	case cmd.Bool("qr"):
		err = accountmod.AuthQR(appID, apiHash, sessionPath, account, pass, newSession)
	case phone == "":
		return fmt.Errorf("either --phone or --qr is required")
	default:
		err = accountmod.Auth(phone, appID, apiHash, sessionPath, account, pass, newSession)
	}
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to authenticate with Telegram")
	}

	c := struct {
		Telegram struct {
			Command string `json:"command"`
			Env     struct {
				AppID   string `json:"TG_APP_ID"`
				APIHash string `json:"TG_API_HASH"`
			} `json:"env"`
		} `json:"telegram"`
	}{
		Telegram: struct {
			Command string `json:"command"`
			Env     struct {
				AppID   string `json:"TG_APP_ID"`
				APIHash string `json:"TG_API_HASH"`
			} `json:"env"`
		}{
			Command: "telegram-mcp",
			Env: struct {
				AppID   string `json:"TG_APP_ID"`
				APIHash string `json:"TG_API_HASH"`
			}{
				// Placeholders: the real values stay in the user's env / .env.
				AppID:   "<your TG_APP_ID>",
				APIHash: "<your TG_API_HASH>",
			},
		},
	}

	data, _ := json.MarshalIndent(c, "", "\t")
	log.Info().RawJSON("config", data).Msg("Successfully authenticated with Telegram")

	return nil
}
