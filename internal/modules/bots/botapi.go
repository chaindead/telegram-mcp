package bots

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// The Bot API tools act as a bot you own. The token comes from the
// account's own bot login (auth --bot) or from TG_BOT_TOKENS. Tokens are
// never shown, logged or put in errors.

const (
	botAPIBase      = "https://api.telegram.org"
	botAPITimeout   = 15 * time.Second
	botUploadTimout = 5 * time.Minute
)

type botAPI struct {
	base   string
	http   *http.Client
	tokens []string // TG_BOT_TOKENS

	mu    sync.Mutex
	names map[string]string // lower-case username -> token, for TG_BOT_TOKENS
}

func newBotAPI() *botAPI {
	return &botAPI{base: botAPIBase, http: &http.Client{Timeout: botUploadTimout}}
}

// SetBotTokens sets the Bot API tokens of bots you own (TG_BOT_TOKENS).
func (c *Module) SetBotTokens(tokens []string) {
	var clean []string
	for _, t := range tokens {
		if t = strings.TrimSpace(t); t != "" {
			clean = append(clean, t)
		}
	}
	c.bots.mu.Lock()
	c.bots.tokens, c.bots.names = clean, nil
	c.bots.mu.Unlock()
}

type botAPIResult struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
}

// call runs one Bot API method with JSON parameters. Errors name the method,
// never the URL, because the URL holds the token.
func (b *botAPI) call(ctx context.Context, token, method string, params any) (json.RawMessage, error) {
	body, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	return b.do(ctx, token, method, "application/json", bytes.NewReader(body))
}

// callFiles runs a Bot API method as multipart/form-data, uploading files
// (form field -> file in the upload folder). Other parameters that are not
// strings are sent as JSON.
func (b *botAPI) callFiles(ctx context.Context, token, method string, params map[string]any, files map[string]kernel.UploadFile) (json.RawMessage, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range params {
		s, ok := v.(string)
		if !ok {
			data, err := json.Marshal(v)
			if err != nil {
				return nil, err
			}
			s = string(data)
		}
		if err := w.WriteField(k, s); err != nil {
			return nil, err
		}
	}
	fields := make([]string, 0, len(files))
	for k := range files {
		fields = append(fields, k)
	}
	sort.Strings(fields)
	for _, field := range fields {
		f := files[field]
		part, err := w.CreateFormFile(field, f.Name)
		if err != nil {
			return nil, err
		}
		src, err := os.Open(f.Path)
		if err != nil {
			return nil, fmt.Errorf("open %s: %w", f.Name, err)
		}
		_, err = io.Copy(part, src)
		src.Close()
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f.Name, err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return b.do(ctx, token, method, w.FormDataContentType(), &buf)
}

func (b *botAPI) do(ctx context.Context, token, method, contentType string, body io.Reader) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, b.base+"/bot"+token+"/"+method, body)
	if err != nil {
		return nil, fmt.Errorf("bot api %s: bad request", method)
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := b.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("bot api %s: timed out", method)
		}
		return nil, fmt.Errorf("bot api %s: request failed", method)
	}
	defer resp.Body.Close()

	var res botAPIResult
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, fmt.Errorf("bot api %s: HTTP %d", method, resp.StatusCode)
	}
	if !res.OK {
		return nil, fmt.Errorf("bot api %s: %s", method, strings.ReplaceAll(res.Description, token, "<token>"))
	}
	return res.Result, nil
}

// knownNames asks getMe once per TG_BOT_TOKENS entry.
func (b *botAPI) knownNames(ctx context.Context) (map[string]string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.names != nil {
		return b.names, nil
	}
	names := map[string]string{}
	for i, token := range b.tokens {
		raw, err := b.call(ctx, token, "getMe", struct{}{})
		if err != nil {
			return nil, fmt.Errorf("TG_BOT_TOKENS entry %d: %w", i+1, err)
		}
		var me struct {
			Username string `json:"username"`
		}
		if err := json.Unmarshal(raw, &me); err != nil {
			return nil, fmt.Errorf("TG_BOT_TOKENS entry %d: bad getMe answer", i+1)
		}
		names[strings.ToLower(me.Username)] = token
	}
	b.names = names // only after every token answered, so a failure is retried
	return names, nil
}

// bot is the bot a Bot API tool acts as.
type bot struct {
	token    string
	username string
}

func (b bot) handle() string { return "@" + b.username }

// id is the bot's user id: the part of the token before the colon.
func (b bot) id() int64 {
	id, _ := kernel.BotTokenID(b.token)
	return id
}

var errNoBotToken = errors.New("no bot to act as: log this account in with `telegram-mcp auth --bot`, or set TG_BOT_TOKENS to tokens from @BotFather")

// pickBot finds the bot by @username. Empty means the account's own bot
// (bot login), or the only bot in TG_BOT_TOKENS.
func (c *Module) pickBot(ctx context.Context, name string) (bot, error) {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "@"))
	var own *kernel.BotLogin
	if c.Client != nil {
		own = c.Client.Bot
	}
	if own != nil && (want == "" || strings.EqualFold(own.Username, want)) {
		return bot{token: own.Token, username: own.Username}, nil
	}

	c.bots.mu.Lock()
	n := len(c.bots.tokens)
	c.bots.mu.Unlock()
	if n == 0 {
		if own != nil {
			return bot{}, fmt.Errorf("this account is @%s; to act as @%s add its token to TG_BOT_TOKENS", own.Username, want)
		}
		return bot{}, errNoBotToken
	}

	names, err := c.bots.knownNames(ctx)
	if err != nil {
		return bot{}, err
	}
	if want == "" && len(names) == 1 {
		for username, token := range names {
			return bot{token: token, username: username}, nil
		}
	}
	if token, ok := names[want]; ok && want != "" {
		return bot{token: token, username: want}, nil
	}

	known := make([]string, 0, len(names)+1)
	if own != nil {
		known = append(known, "@"+own.Username)
	}
	for username := range names {
		known = append(known, "@"+username)
	}
	sort.Strings(known)
	if want == "" {
		return bot{}, fmt.Errorf("name the bot to act as: one of %s", strings.Join(known, ", "))
	}
	return bot{}, fmt.Errorf("no token for @%s in TG_BOT_TOKENS (known: %s)", want, strings.Join(known, ", "))
}

// callTimeout runs one Bot API method under the usual timeout.
func (c *Module) callTimeout(b bot, method string, params any) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), botAPITimeout)
	defer cancel()
	return c.bots.call(ctx, b.token, method, params)
}
