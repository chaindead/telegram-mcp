package account

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth"
	"github.com/gotd/td/tg"
	"github.com/rs/zerolog/log"
	"golang.org/x/term"
)

func Auth(phone string, appID int64, appHash string, sessionPath, account string, password string, newSession bool) error {
	if err := kernel.ValidAccountLabel(account); err != nil {
		return err
	}
	if newSession {
		if err := kernel.ResetSession(sessionPath, account); err != nil {
			return fmt.Errorf("reset session: %w", err)
		}
	}

	sessionDir := filepath.Dir(sessionPath)
	if err := os.MkdirAll(sessionDir, 0700); err != nil {
		return fmt.Errorf("mkdir(%s): %w", sessionDir, err)
	}

	storage, err := kernel.NewSessionStorage(sessionPath, account)
	if err != nil {
		return fmt.Errorf("session storage: %w", err)
	}

	opts := telegram.Options{
		SessionStorage: storage,
		Device:         kernel.DeviceConfig(),
	}
	if newOpts, err := telegram.OptionsFromEnvironment(opts); err != nil {
		log.Warn().Err(err).Msg("Failed to load OptionsFromEnvironment, skipping")
	} else {
		opts = newOpts
	}

	client := telegram.NewClient(int(appID), appHash, opts)

	if err := client.Run(context.Background(), func(ctx context.Context) error {
		// Authenticate if needed
		stdin := bufio.NewReader(os.Stdin)
		codeAuth := auth.CodeAuthenticatorFunc(func(_ context.Context, _ *tg.AuthSentCode) (string, error) {
			fmt.Print("📩 Enter code: ")
			code, err := stdin.ReadString('\n')
			if err != nil {
				return "", fmt.Errorf("read code: %w", err)
			}

			return strings.TrimSpace(code), nil
		})
		flow := auth.NewFlow(promptPassword{
			UserAuthenticator: auth.Constant(phone, password, codeAuth),
			password:          password,
		}, auth.SendCodeOptions{})

		err := client.Auth().IfNecessary(ctx, flow)
		if errors.Is(err, auth.ErrPasswordInvalid) && password == "" {
			// The prompt already had one try; give two more.
			fmt.Println("Wrong 2FA password.")
			err = checkPasswordTries(ctx, client, "", 2)
		}
		if err != nil {
			return fmt.Errorf("auth: %w", err)
		}

		// Get current user info
		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self info: %w", err)
		}

		log.Info().
			Str("first_name", self.FirstName).
			Str("last_name", self.LastName).
			Str("username", self.Username).
			Int64("id", self.ID).
			Msg("Logged in as")

		return nil
	}); err != nil {
		return fmt.Errorf("client error: %w", err)
	}

	return nil
}

// promptPassword asks for the 2FA password with hidden input when the
// account has one and --password was not given, so the password does not
// end up in the shell history.
type promptPassword struct {
	auth.UserAuthenticator
	password string
}

func (p promptPassword) Password(_ context.Context) (string, error) {
	if p.password != "" {
		return p.password, nil
	}
	return readHiddenPassword()
}

func readHiddenPassword() (string, error) {
	fmt.Print("🔐 2FA password (hidden): ")
	pw, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Println()
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return strings.TrimSpace(string(pw)), nil
}

// checkPassword sends the 2FA password, asking for it (hidden) when it was
// not given. A typed password gets up to three tries.
func checkPassword(ctx context.Context, client *telegram.Client, password string) error {
	return checkPasswordTries(ctx, client, password, 3)
}

func checkPasswordTries(ctx context.Context, client *telegram.Client, password string, tries int) error {
	if password != "" {
		_, err := client.Auth().Password(ctx, password)
		return err
	}
	var err error
	for i := 0; i < tries; i++ {
		var pw string
		if pw, err = readHiddenPassword(); err != nil {
			return err
		}
		if _, err = client.Auth().Password(ctx, pw); !errors.Is(err, auth.ErrPasswordInvalid) {
			return err
		}
		if i < tries-1 {
			fmt.Println("Wrong 2FA password, try again.")
		}
	}
	return err
}
