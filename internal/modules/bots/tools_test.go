package bots

import (
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
)

const ownToken = "555000111:AAOwnBotTokenOwnBotTokenOwnBotTok"

// botCall is one request the fake Bot API saw.
type botCall struct {
	token  string
	method string
	body   map[string]any
	files  map[string]string // form field -> file name
}

// fakeAPI is a Bot API that answers like Telegram for the methods the
// tools use and records every call.
type fakeAPI struct {
	mu    sync.Mutex
	calls []botCall
}

func (f *fakeAPI) methods() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var m []string
	for _, c := range f.calls {
		m = append(m, c.method)
	}
	return strings.Join(m, ",")
}

func (f *fakeAPI) last() botCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[len(f.calls)-1]
}

func newFakeAPI(t *testing.T) (*fakeAPI, *httptest.Server) {
	t.Helper()
	f := &fakeAPI{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/bot"), "/", 2)
		call := botCall{token: parts[0], method: parts[1], body: map[string]any{}, files: map[string]string{}}
		ct, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if ct == "multipart/form-data" {
			mr := multipart.NewReader(r.Body, params["boundary"])
			for {
				p, err := mr.NextPart()
				if err != nil {
					break
				}
				data, _ := io.ReadAll(p)
				if p.FileName() != "" {
					call.files[p.FormName()] = p.FileName()
				} else {
					call.body[p.FormName()] = string(data)
				}
			}
		} else {
			_ = json.NewDecoder(r.Body).Decode(&call.body)
		}
		f.mu.Lock()
		f.calls = append(f.calls, call)
		f.mu.Unlock()

		msg := map[string]any{"message_id": 42, "chat": map[string]any{"id": -1001234567890, "type": "channel", "title": "News", "username": "news"}}
		var result any = true
		switch call.method {
		case "getMe":
			name := "shop_bot"
			if call.token == ownToken {
				name = "own_bot"
			}
			result = map[string]any{"id": 555000111, "username": name, "first_name": "Own"}
		case "getChat":
			result = map[string]any{"id": -1001234567890, "type": "channel", "title": "News", "photo": map[string]any{"small_file_id": "x"}}
		case "sendMessage", "sendPhoto", "sendPoll", "editMessageReplyMarkup":
			result = msg
		case "sendMediaGroup":
			result = []any{msg, map[string]any{"message_id": 43, "chat": msg["chat"]}}
		case "copyMessages":
			result = []any{map[string]any{"message_id": 7}, map[string]any{"message_id": 8}}
		case "getChatAdministrators":
			result = []any{map[string]any{"status": "administrator", "user": map[string]any{"id": 9, "first_name": "Ann"}, "can_post_messages": true, "can_edit_messages": false}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": result})
	}))
	t.Cleanup(srv.Close)
	return f, srv
}

// ownBot is a bot account's module with sending on and an upload folder.
func ownBot(t *testing.T) (*Module, *fakeAPI, string) {
	t.Helper()
	kc, dir := kerneltest.UploadClient(t)
	kc.SetSendPolicy(kernel.SendPolicy{Enabled: true, MaxPerHour: 20, MaxSameText: 2})
	kc.Bot = &kernel.BotLogin{ID: 555000111, Username: "own_bot", Token: ownToken}
	f, srv := newFakeAPI(t)
	m := New(kc)
	m.bots.base = srv.URL
	return m, f, dir
}

func TestSendMessageMarkdownButtons(t *testing.T) {
	m, f, _ := ownBot(t)
	rsp, err := m.SendMessage(BotSendMessageArguments{
		Chat:    "@news",
		Text:    "**Sale** today: [shop](https://ex.com)",
		Format:  "markdown",
		Buttons: [][]BotButton{{{Text: "Open", URL: "https://ex.com"}, {Text: "Code", CopyText: "SALE20"}}},
		Silent:  true,
		TopicID: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[BotPostResponse](t, rsp.Content[0].TextContent.Text)
	if got.Link != "https://t.me/news/42" || got.Bot != "@own_bot" || got.ChatID != -1001234567890 {
		t.Fatalf("%+v", got)
	}
	// The own login needs no getMe; the @username is looked up once.
	if f.methods() != "getChat,sendMessage" {
		t.Fatalf("calls %s", f.methods())
	}
	c := f.last()
	if c.token != ownToken || c.body["parse_mode"] != "HTML" || c.body["text"] != `<b>Sale</b> today: <a href="https://ex.com">shop</a>` {
		t.Fatalf("body %v", c.body)
	}
	if c.body["disable_notification"] != true || c.body["message_thread_id"] != float64(3) {
		t.Fatalf("options %v", c.body)
	}
	row := c.body["reply_markup"].(map[string]any)["inline_keyboard"].([]any)[0].([]any)
	if row[0].(map[string]any)["url"] != "https://ex.com" || row[1].(map[string]any)["copy_text"].(map[string]any)["text"] != "SALE20" {
		t.Fatalf("buttons %v", row)
	}

	if _, err := m.SendMessage(BotSendMessageArguments{Chat: "@news", Text: "again"}); err != nil {
		t.Fatal(err)
	}
	if f.methods() != "getChat,sendMessage,sendMessage" {
		t.Fatalf("the chat id must be cached: %s", f.methods())
	}
}

func TestSendRefusals(t *testing.T) {
	m, f, _ := ownBot(t)
	bad := []BotSendMessageArguments{
		{Chat: "@news", Text: ""},
		{Chat: "@news", Text: "x", Format: "rtf"},
		{Chat: "@news", Text: "x", Buttons: [][]BotButton{{{Text: "both", URL: "https://a.b", CallbackData: "x"}}}},
		{Chat: "@news", Text: "x", Buttons: [][]BotButton{{{Text: "js", URL: "javascript:alert(1)"}}}},
		{Chat: "@news", Text: "x", Buttons: [][]BotButton{{}}},
		{Chat: "t.me/+invite", Text: "x"},
		{Chat: "not a chat", Text: "x"},
	}
	for _, a := range bad {
		if _, err := m.SendMessage(a); err == nil {
			t.Errorf("%+v: want error", a)
		}
	}
	if f.methods() != "" {
		t.Fatalf("invalid input must not reach the Bot API: %s", f.methods())
	}

	m.Client.SetSendPolicy(kernel.SendPolicy{})
	if _, err := m.SendMessage(BotSendMessageArguments{Chat: "-1001234567890", Text: "x"}); err == nil || !strings.Contains(err.Error(), "TG_ALLOW_SEND") {
		t.Fatalf("sending off: %v", err)
	}
	if f.methods() != "" {
		t.Fatalf("nothing may be sent with sending off: %s", f.methods())
	}
}

func TestParseBotChat(t *testing.T) {
	cases := map[string]string{
		"@news":                      "@news",
		"news":                       "@news",
		"https://t.me/news/12":       "@news",
		"t.me/c/1234567890/5":        "-1001234567890",
		"-1001234567890":             "-1001234567890",
		"chn[1234567890:99]":         "-1001234567890",
		"chn[77:1]":                  "-1000000000077",
		"cht[77]":                    "-77",
		"usr[9:1]":                   "9",
		"9":                          "9",
		"https://telegram.me/FooBar": "@FooBar",
	}
	for in, want := range cases {
		got, err := parseBotChat(in)
		if err != nil || got.param != want {
			t.Errorf("%q: got %q %v, want %q", in, got.param, err, want)
		}
	}
	if c, _ := parseBotChat("-1001234567890"); c.kind != kernel.PeerKindChannel || c.id != 1234567890 {
		t.Fatalf("%+v", c)
	}
}

func TestSendMediaUpload(t *testing.T) {
	m, f, dir := ownBot(t)
	kerneltest.WriteFile(t, filepath.Join(dir, "promo.jpg"), 100)
	_, err := m.SendMedia(BotSendMediaArguments{
		Chat: "-1001234567890", File: "promo.jpg", Caption: "_new_", Format: "markdown", Spoiler: true,
		Buttons: [][]BotButton{{{Text: "Buy", URL: "https://ex.com"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	c := f.last()
	if c.method != "sendPhoto" || c.files["photo"] != "promo.jpg" || c.body["caption"] != "<i>new</i>" || c.body["has_spoiler"] != "true" {
		t.Fatalf("%+v", c)
	}
	if !strings.Contains(c.body["reply_markup"].(string), `"url":"https://ex.com"`) {
		t.Fatalf("markup %v", c.body["reply_markup"])
	}

	if _, err := m.SendMedia(BotSendMediaArguments{Chat: "-1001234567890", File: "../etc/passwd"}); err == nil {
		t.Fatal("files outside the upload folder must be refused")
	}
	if _, err := m.SendMedia(BotSendMediaArguments{Chat: "-1001234567890", FileID: "AgAD"}); err == nil {
		t.Fatal("a file_id needs a type")
	}
	if _, err := m.SendMedia(BotSendMediaArguments{Chat: "-1001234567890", URL: "https://ex.com/a.mp4", File: "promo.jpg"}); err == nil {
		t.Fatal("two sources must be refused")
	}
}

func TestSendAlbum(t *testing.T) {
	m, f, dir := ownBot(t)
	kerneltest.WriteFile(t, filepath.Join(dir, "a.jpg"), 10)
	rsp, err := m.SendAlbum(BotSendAlbumArguments{Chat: "-1001234567890", Items: []BotAlbumItem{
		{File: "a.jpg", Caption: "**one**"}, {URL: "https://ex.com/b.mp4"},
	}, Format: "markdown"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[BotPostResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.MessageIDs) != 2 {
		t.Fatalf("%+v", got)
	}
	c := f.last()
	if c.method != "sendMediaGroup" || c.files["file0"] != "a.jpg" {
		t.Fatalf("%+v", c)
	}
	var media []map[string]any
	_ = json.Unmarshal([]byte(c.body["media"].(string)), &media)
	if media[0]["media"] != "attach://file0" || media[0]["caption"] != "<b>one</b>" || media[1]["type"] != "video" {
		t.Fatalf("media %v", media)
	}

	if _, err := m.SendAlbum(BotSendAlbumArguments{Chat: "-1001234567890", Items: []BotAlbumItem{{File: "a.jpg"}, {URL: "https://ex.com/x.pdf"}}}); err == nil {
		t.Fatal("photos and documents cannot mix")
	}
}

func TestEditPinCopyDelete(t *testing.T) {
	m, f, _ := ownBot(t)
	if _, err := m.EditMessage(BotEditMessageArguments{Chat: "-1001234567890", MessageID: 42}); err == nil {
		t.Fatal("an edit without changes must fail")
	}
	if _, err := m.EditMessage(BotEditMessageArguments{Chat: "-1001234567890", MessageID: 42, RemoveButtons: true}); err != nil {
		t.Fatal(err)
	}
	if c := f.last(); c.method != "editMessageReplyMarkup" || len(c.body["reply_markup"].(map[string]any)["inline_keyboard"].([]any)) != 0 {
		t.Fatalf("%+v", c)
	}

	if _, err := m.PinMessage(BotPinMessageArguments{Chat: "-1001234567890", MessageID: 42}); err != nil {
		t.Fatal(err)
	}
	if c := f.last(); c.method != "pinChatMessage" || c.body["disable_notification"] != true {
		t.Fatalf("%+v", c)
	}

	rsp, err := m.CopyMessages(BotCopyMessagesArguments{FromChat: "-1009", MessageIDs: []int{5, 3}, Chat: "-1001234567890"})
	if err != nil {
		t.Fatal(err)
	}
	if c := f.last(); c.method != "copyMessages" || c.body["message_ids"].([]any)[0] != float64(3) {
		t.Fatalf("ids must be sorted: %+v", c)
	}
	if got := kerneltest.Decode[BotPostResponse](t, rsp.Content[0].TextContent.Text); got.Link != "https://t.me/c/1234567890/7" {
		t.Fatalf("%+v", got)
	}

	if _, err := m.DeleteMessages(BotDeleteMessagesArguments{Chat: "-1001234567890", MessageIDs: []int{42}}); err != nil {
		t.Fatal(err)
	}
	if f.last().method != "deleteMessages" {
		t.Fatal(f.methods())
	}
}

func TestManageAndInfo(t *testing.T) {
	m, f, _ := ownBot(t)
	rsp, err := m.GetChatAdmins(BotChatArguments{Chat: "-1001234567890"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[BotMembersResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Members) != 1 || got.Members[0].Name != "Ann" || len(got.Members[0].Rights) != 1 || got.Members[0].Rights[0] != "post_messages" {
		t.Fatalf("%+v", got)
	}

	rsp, err = m.GetChat(BotChatArguments{Chat: "-1001234567890"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(rsp.Content[0].TextContent.Text, "small_file_id") {
		t.Fatal("photo file ids must be dropped")
	}
	if c := f.last(); c.method != "getChatMember" || c.body["user_id"] != float64(555000111) {
		t.Fatalf("the bot's own status: %+v", c)
	}

	empty := ""
	if _, err := m.EditChat(BotEditChatArguments{Chat: "-1001234567890", Title: "New", Description: &empty}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(f.methods(), "setChatTitle,setChatDescription") {
		t.Fatal(f.methods())
	}
	if _, err := m.CreateInviteLink(BotInviteLinkArguments{Chat: "-1001234567890", JoinRequest: true, MemberLimit: 5}); err == nil {
		t.Fatal("join_request with member_limit must fail")
	}
	if _, err := m.BanMember(BotBanArguments{Chat: "-1001234567890", UserID: 9, Hours: 2}); err != nil {
		t.Fatal(err)
	}
	if c := f.last(); c.method != "banChatMember" || c.body["until_date"] == nil {
		t.Fatalf("%+v", c)
	}
	if _, err := m.AnswerJoinRequest(BotJoinRequestArguments{Chat: "-1001234567890", UserID: 9, Approve: true}); err != nil || f.last().method != "approveChatJoinRequest" {
		t.Fatalf("%v %s", err, f.methods())
	}

	name := "Shop"
	if _, err := m.SetProfile(BotSetProfileArguments{Name: &name, LanguageCode: "uk"}); err != nil {
		t.Fatal(err)
	}
	if c := f.last(); c.method != "setMyName" || c.body["language_code"] != "uk" {
		t.Fatalf("%+v", c)
	}
	rsp, err = m.GetInfo(BotInfoArguments{})
	if err != nil {
		t.Fatal(err)
	}
	info := kerneltest.Decode[BotInfoResponse](t, rsp.Content[0].TextContent.Text)
	if len(info.Bots) != 1 || info.Bots[0].Bot != "@own_bot" || !info.Bots[0].OwnLogin {
		t.Fatalf("%+v", info)
	}
}

// With the own login and TG_BOT_TOKENS, an empty bot means the own bot and
// other bots are found by username.
func TestPickBot(t *testing.T) {
	m, f, _ := ownBot(t)
	m.SetBotTokens([]string{fakeBotToken})
	b, err := m.botFor("")
	if err != nil || b.token != ownToken {
		t.Fatalf("%+v %v", b, err)
	}
	if _, err := m.botFor("@nobody"); err == nil || !strings.Contains(err.Error(), "@own_bot") {
		t.Fatalf("unknown bot must list the known ones: %v", err)
	}
	if !strings.Contains(f.methods(), "getMe") {
		t.Fatal("TG_BOT_TOKENS entries are named with getMe")
	}

	// Without the own login, two tokens need the bot named.
	two := New(&kernel.Client{})
	two.bots.base = m.bots.base
	two.SetBotTokens([]string{fakeBotToken, ownToken})
	if _, err := two.botFor(""); err == nil || !strings.Contains(err.Error(), "name the bot") {
		t.Fatalf("%v", err)
	}
}
