package kernel

import (
	"context"
	"fmt"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	"github.com/rs/zerolog/log"
	"golang.org/x/time/rate"
)

const (
	// Conservative request rate for a personal account.
	requestsPerSecond = 2
	requestsBurst     = 3

	// File parts (upload.getFile and its hashes) have their own budget, so a
	// download does not starve the other tools.
	filePartsPerSecond = 5
	filePartsBurst     = 5

	// FLOOD_WAITs up to this long are waited out once; longer ones are
	// returned to the caller instead of retried.
	maxFloodWaitRetry = 5 * time.Second
)

// safetyMiddlewares limits request rate and handles FLOOD_WAIT without hammering Telegram.
func safetyMiddlewares() []telegram.Middleware {
	general := rate.NewLimiter(rate.Limit(requestsPerSecond), requestsBurst)
	files := rate.NewLimiter(rate.Limit(filePartsPerSecond), filePartsBurst)
	limiterFor := func(input bin.Encoder) *rate.Limiter {
		switch input.(type) {
		case *tg.UploadGetFileRequest, *tg.UploadGetFileHashesRequest, *tg.UploadSaveFilePartRequest, *tg.UploadSaveBigFilePartRequest:
			return files
		}
		return general
	}

	return []telegram.Middleware{
		telegram.MiddlewareFunc(func(next tg.Invoker) telegram.InvokeFunc {
			return func(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
				limiter := limiterFor(input)
				if err := limiter.Wait(ctx); err != nil {
					return err
				}

				err := next.Invoke(ctx, input, output)
				d, ok := tgerr.AsFloodWait(err)
				if !ok {
					return err
				}

				if d > maxFloodWaitRetry {
					log.Warn().Dur("wait", d).Str("request", fmt.Sprintf("%T", input)).Msg("FLOOD_WAIT: not retrying")
					return fmt.Errorf("telegram rate limit: wait %s before retrying: %w", d.Round(time.Second), err)
				}

				log.Warn().Dur("wait", d).Str("request", fmt.Sprintf("%T", input)).Msg("FLOOD_WAIT: waiting once")
				select {
				case <-time.After(d + time.Second):
				case <-ctx.Done():
					return ctx.Err()
				}
				if err := limiter.Wait(ctx); err != nil {
					return err
				}
				return next.Invoke(ctx, input, output)
			}
		}),
	}
}
