package tg

import (
	"github.com/gotd/td/telegram"
	"github.com/rs/zerolog/log"
)

type Client struct {
	appID   int
	appHash string
	storage telegram.SessionStorage
}

func New(appID int, appHash, sessionPath string) *Client {
	storage, err := NewSessionStorage(sessionPath)
	if err != nil {
		log.Fatal().Err(err).Str("session", sessionPath).Msg("Failed to open session storage")
	}

	return &Client{
		appID:   appID,
		appHash: appHash,
		storage: storage,
	}
}

func (c *Client) T() *telegram.Client {
	opts := telegram.Options{
		SessionStorage: c.storage,
		NoUpdates:      true,
	}
	opts, _ = telegram.OptionsFromEnvironment(opts)
	return telegram.NewClient(c.appID, c.appHash, opts)
}
