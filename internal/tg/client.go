package tg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/updates"
	"github.com/gotd/td/tg"
	"github.com/rs/zerolog/log"
)

const (
	connectTimeout = 30 * time.Second
	callTimeout    = 60 * time.Second
)

// Client keeps one MTProto connection open for the whole server lifetime
// instead of reconnecting on every tool call.
type Client struct {
	appID   int
	appHash string
	storage telegram.SessionStorage
	peers   *PeerCache

	sendPolicy   SendPolicy
	exportDir    string
	sends        *sendLog
	audit        *auditLog
	access       *chatAccess
	accountLabel string
	bots         *botAPI
	lookups      *lookupCap
	joins        *lookupCap
	aliases      *aliasStore
	events       *eventLog
	updates      *updates.Manager
	bursts       *burstTracker
	feed         *incomingFeed
	phones       *phoneCap
	contacts     contactsCache

	downloadDir string
	downloadMax int64
	uploadDir   string
	uploadMax   int64
	downloads   downloadJobs

	// testAPI replaces the Telegram connection in unit tests (tgmock).
	testAPI *tg.Client

	mu     sync.Mutex
	tc     *telegram.Client
	api    *tg.Client
	cancel context.CancelFunc
}

// New opens the default account of a session path (JSON file or SQLite).
func New(appID int, appHash, sessionPath string) *Client {
	storage, err := NewSessionStorage(sessionPath, DefaultAccount)
	if err != nil {
		log.Fatal().Err(err).Str("session", sessionPath).Msg("Failed to open session storage")
	}

	var db *sql.DB
	if s, ok := storage.(*SQLiteSession); ok {
		db = s.db
	}
	return newClient(appID, appHash, storage, db, DefaultAccount)
}

// NewAccount returns the client of one account in a shared database.
func NewAccount(appID int, appHash string, db *sql.DB, account string) *Client {
	return newClient(appID, appHash, NewAccountSession(db, account), db, account)
}

func newClient(appID int, appHash string, storage telegram.SessionStorage, db *sql.DB, account string) *Client {
	peers, err := NewPeerCache(db, account)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to open peer cache")
	}

	sends, err := newSendLog(db, account)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to open send log")
	}

	audit, err := newAuditLog(db, account)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to open audit log")
	}

	phones, err := newPhoneCap(db, account, DefaultPhoneLookupsPerDay)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to open phone lookup log")
	}

	aliases, err := newAliasStore(db, account)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to open contact aliases")
	}

	return &Client{
		aliases:      aliases,
		phones:       phones,
		appID:        appID,
		appHash:      appHash,
		storage:      storage,
		peers:        peers,
		sends:        sends,
		audit:        audit,
		accountLabel: account,
		lookups:      newLookupCap("username lookup", 30, 10),
		joins:        newLookupCap("channel join", joinsPerHour, 2),
	}
}

func (c *Client) options() telegram.Options {
	opts := telegram.Options{
		SessionStorage: c.storage,
		Device:         deviceConfig(),
		NoUpdates:      true,
		Middlewares:    safetyMiddlewares(),
	}
	if c.updates != nil {
		opts.NoUpdates = false
		opts.UpdateHandler = c.updates
	}
	opts, _ = telegram.OptionsFromEnvironment(opts)
	return opts
}

// T returns a new, not yet started client (used by cmd/test).
func (c *Client) T() *telegram.Client {
	return telegram.NewClient(c.appID, c.appHash, c.options())
}

// connect starts the shared connection if it is not running yet.
func (c *Client) connect() (*telegram.Client, *tg.Client, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.testAPI != nil {
		return nil, c.testAPI, nil
	}
	if c.api != nil {
		return c.tc, c.api, nil
	}

	tc := c.T()
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan struct{})
	done := make(chan error, 1)

	go func() {
		err := tc.Run(ctx, func(ctx context.Context) error {
			status, err := tc.Auth().Status(ctx)
			if err != nil {
				return fmt.Errorf("auth status: %w", err)
			}
			if !status.Authorized {
				return errors.New("session is not authorized: run `telegram-mcp auth --qr`")
			}
			close(ready)
			if c.updates != nil {
				self, err := tc.Self(ctx)
				if err != nil {
					return fmt.Errorf("get self: %w", err)
				}
				// Starts from the current state: nothing from before is replayed.
				return c.updates.Run(ctx, tc.API(), self.ID, updates.AuthOptions{Forget: true})
			}
			<-ctx.Done()
			return ctx.Err()
		})
		done <- err

		c.mu.Lock()
		if c.tc == tc {
			c.tc, c.api, c.cancel = nil, nil, nil
		}
		c.mu.Unlock()

		if err != nil && !errors.Is(err, context.Canceled) {
			log.Warn().Err(err).Msg("Telegram connection stopped; will reconnect on next call")
		}
	}()

	select {
	case <-ready:
		c.tc, c.api, c.cancel = tc, tc.API(), cancel
		log.Info().Msg("Telegram connection ready")
		return c.tc, c.api, nil
	case err := <-done:
		cancel()
		return nil, nil, fmt.Errorf("connect: %w", err)
	case <-time.After(connectTimeout):
		cancel()
		return nil, nil, errors.New("connect: timeout")
	}
}

// do runs fn against the shared connection with a per-call timeout.
func (c *Client) do(fn func(ctx context.Context, tc *telegram.Client, api *tg.Client) error) error {
	return c.doTimeout(callTimeout, fn)
}

// doTimeout is do with a custom timeout, for long operations such as export.
func (c *Client) doTimeout(timeout time.Duration, fn func(ctx context.Context, tc *telegram.Client, api *tg.Client) error) error {
	tc, api, err := c.connect()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	return fn(ctx, tc, api)
}

// currentAPI returns the live API client, or nil when not connected.
func (c *Client) currentAPI() *tg.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.testAPI != nil {
		return c.testAPI
	}
	return c.api
}

// Close stops the shared connection.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancel != nil {
		c.cancel()
	}
}
