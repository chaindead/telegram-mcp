package tg

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/telegram/auth/qrlogin"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/rs/zerolog/log"
	"golang.org/x/term"
	"rsc.io/qr"
)

// AuthQR logs in by showing a QR code that is scanned in the Telegram app
// (Settings → Devices → Link Desktop Device).
func AuthQR(appID int64, appHash string, sessionPath, account string, password string, newSession bool) error {
	if err := ValidAccountLabel(account); err != nil {
		return err
	}
	if newSession {
		if err := ResetSession(sessionPath, account); err != nil {
			return fmt.Errorf("reset session: %w", err)
		}
	}

	sessionDir := filepath.Dir(sessionPath)
	if err := os.MkdirAll(sessionDir, 0700); err != nil {
		return fmt.Errorf("mkdir(%s): %w", sessionDir, err)
	}

	storage, err := NewSessionStorage(sessionPath, account)
	if err != nil {
		return fmt.Errorf("session storage: %w", err)
	}

	dispatcher := tg.NewUpdateDispatcher()
	loggedIn := qrlogin.OnLoginToken(dispatcher)

	opts := telegram.Options{
		SessionStorage: storage,
		Device:         deviceConfig(),
		UpdateHandler:  dispatcher,
	}
	if newOpts, err := telegram.OptionsFromEnvironment(opts); err != nil {
		log.Warn().Err(err).Msg("Failed to load OptionsFromEnvironment, skipping")
	} else {
		opts = newOpts
	}

	client := telegram.NewClient(int(appID), appHash, opts)
	pngPath := filepath.Join(sessionDir, "login-qr.png")

	return client.Run(context.Background(), func(ctx context.Context) error {
		status, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("auth status: %w", err)
		}

		if !status.Authorized {
			_, err = client.QR().Auth(ctx, loggedIn, func(_ context.Context, token qrlogin.Token) error {
				return showQR(token, pngPath)
			})
			if tgerr.Is(err, "SESSION_PASSWORD_NEEDED") {
				if password == "" {
					fmt.Print("🔐 2FA password (hidden): ")
					pw, rerr := term.ReadPassword(int(os.Stdin.Fd()))
					fmt.Println()
					if rerr != nil {
						return fmt.Errorf("read password: %w", rerr)
					}
					password = strings.TrimSpace(string(pw))
				}
				_, err = client.Auth().Password(ctx, password)
			}
			if err != nil {
				return fmt.Errorf("qr auth: %w", err)
			}
			_ = os.Remove(pngPath)
		}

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
	})
}

func showQR(token qrlogin.Token, pngPath string) error {
	code, err := qr.Encode(token.URL(), qr.M)
	if err != nil {
		return fmt.Errorf("encode qr: %w", err)
	}

	if err := os.WriteFile(pngPath, code.PNG(), 0600); err != nil {
		log.Warn().Err(err).Msg("Failed to write QR png")
	}

	// Render with half blocks: light modules on dark background, 2 rows per line,
	// with a 2-module quiet zone so phones can read it on dark terminals.
	const quiet = 2
	var b strings.Builder
	black := func(x, y int) bool { return code.Black(x, y) }
	for y := -quiet; y < code.Size+quiet; y += 2 {
		for x := -quiet; x < code.Size+quiet; x++ {
			top, bottom := !black(x, y), !black(x, y+1)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		b.WriteString("\n")
	}

	fmt.Println()
	fmt.Print(b.String())
	fmt.Printf("\nScan in Telegram: Settings → Devices → Link Desktop Device\n")
	fmt.Printf("Expires %s. PNG copy: %s\n\n", token.Expires().Local().Format("15:04:05"), pngPath)

	return nil
}
