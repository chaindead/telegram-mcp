package contacts

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

func contactsResult() *tg.ContactsContacts {
	ann := kerneltest.TestUser(1, 11, "Ann", "ann")
	ann.Phone = "380671112233"
	bob := kerneltest.TestUser(2, 22, "Bob", "")
	bob.Phone = "15550001111"
	eve := kerneltest.TestUser(3, 33, "Eve", "eve")
	return &tg.ContactsContacts{
		Contacts: []tg.Contact{{UserID: 2}, {UserID: 1, Mutual: true}, {UserID: 3}},
		Users:    []tg.UserClass{ann, bob, eve},
	}
}

func TestListContactsFilterAndPaging(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetChatAccess(nil, []string{"eve"})
	c.Peers.Add([]tg.UserClass{kerneltest.TestUser(3, 33, "Eve", "eve")}, nil)

	mock.ExpectCall(&tg.ContactsGetContactsRequest{}).ThenResult(contactsResult())
	rsp, err := c.ListContacts(ListContactsArguments{PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ContactsResponse](t, rsp.Content[0].TextContent.Text)
	// Sorted by title; the blocked contact is hidden.
	if got.Total != 2 || len(got.Results) != 1 || got.Results[0].Title != "Ann" || !got.Results[0].Mutual || !got.HasMore {
		t.Fatalf("%+v", got)
	}

	// The address book is reused for two minutes: no second request.
	rsp, err = c.ListContacts(ListContactsArguments{Query: "+1 555"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ContactsResponse](t, rsp.Content[0].TextContent.Text); got.Total != 1 || got.Results[0].Title != "Bob" {
		t.Fatalf("phone query: %+v", got)
	}
}

func TestMatchContact(t *testing.T) {
	ann := ContactInfo{ChatRef: kernel.ChatRef{Title: "Ann Lee", Username: "annlee"}, Phone: "380671112233"}
	for q, want := range map[string]bool{"ann": true, "@annlee": true, "lee": true, "067 111": true, "+380": true, "12": false, "bob": false, "a1": false} {
		if matchContact(ann, q) != want {
			t.Errorf("%q: want %v", q, want)
		}
	}
}

func TestSearchContactsIsLocal(t *testing.T) {
	c, mock := newMockClient(t)
	// Only the address book is read: a global contacts.search would fail the mock.
	mock.ExpectCall(&tg.ContactsGetContactsRequest{}).ThenResult(contactsResult())
	rsp, err := c.SearchContacts(SearchContactsArguments{Query: "an"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ContactsResponse](t, rsp.Content[0].TextContent.Text); got.Total != 1 || got.Results[0].Username != "ann" {
		t.Fatalf("%+v", got)
	}
	if _, err := c.SearchContacts(SearchContactsArguments{Query: " "}); err == nil {
		t.Fatal("empty query must fail without a request")
	}
}

func TestGetDirectChatByContact(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.ContactsGetContactsRequest{}).ThenResult(contactsResult())
	mock.ExpectCall(&tg.MessagesGetPeerDialogsRequest{Peers: []tg.InputDialogPeerClass{
		&tg.InputDialogPeer{Peer: &tg.InputPeerUser{UserID: 1, AccessHash: 11}},
	}}).ThenResult(&tg.MessagesPeerDialogs{
		Dialogs:  []tg.DialogClass{kerneltest.TestDialog(&tg.PeerUser{UserID: 1}, 3, 0, 40)},
		Messages: []tg.MessageClass{kerneltest.UserMsg(40, 1, "hi")},
		State:    tg.UpdatesState{},
	})

	rsp, err := c.GetDirectChatByContact(ContactQueryArguments{Query: "ann"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[DirectChatsResponse](t, rsp.Content[0].TextContent.Text)
	if got.Total != 1 || !got.Results[0].HasChat || got.Results[0].Unread != 3 || got.Results[0].LastMessage == "" {
		t.Fatalf("%+v", got)
	}
}

func TestGetContactChats(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.GetContactChats(kernel.UserArguments{User: "cht[2]"}); err == nil {
		t.Fatal("a group is not a user: must fail without a request")
	}

	c.Peers.Add([]tg.UserClass{kerneltest.TestUser(1, 11, "Ann", "ann")}, nil)
	ann := &tg.InputPeerUser{UserID: 1, AccessHash: 11}
	mock.ExpectCall(&tg.MessagesGetPeerDialogsRequest{Peers: []tg.InputDialogPeerClass{&tg.InputDialogPeer{Peer: ann}}}).
		ThenResult(&tg.MessagesPeerDialogs{Dialogs: []tg.DialogClass{kerneltest.TestDialog(&tg.PeerUser{UserID: 1}, 0, 0, 7)}, State: tg.UpdatesState{}})
	mock.ExpectCall(&tg.MessagesGetCommonChatsRequest{UserID: &tg.InputUser{UserID: 1, AccessHash: 11}, Limit: 100}).
		ThenResult(&tg.MessagesChats{Chats: []tg.ChatClass{kerneltest.TestChat(2, "Team"), kerneltest.TestChannel(3, 33, "Forum", "forum", true)}})

	rsp, err := c.GetContactChats(kernel.UserArguments{User: "usr[1:11]"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[ContactChatsResponse](t, rsp.Content[0].TextContent.Text)
	if !got.HasChat || got.User.Username != "ann" || len(got.CommonChats) != 2 || got.CommonChats[1].ChatID != -1000000000003 {
		t.Fatalf("%+v", got)
	}
}

func TestResolvePhone(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetPhoneLookupsPerDay(10)

	if _, err := c.ResolvePhone(ResolvePhoneArguments{Phone: "0671112233"}); err == nil {
		t.Fatal("a number without + and country code must fail without a request")
	}

	// A number in the address book is answered locally: no resolvePhone call.
	mock.ExpectCall(&tg.ContactsGetContactsRequest{}).ThenResult(contactsResult())
	rsp, err := c.ResolvePhone(ResolvePhoneArguments{Phone: "+380 67 111-22-33"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ContactInfo](t, rsp.Content[0].TextContent.Text); got.Username != "ann" {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.ContactsResolvePhoneRequest{Phone: "447700900123"}).
		ThenRPCErr(&tgerr.Error{Code: 400, Message: "PHONE_NOT_OCCUPIED", Type: "PHONE_NOT_OCCUPIED"})
	if _, err := c.ResolvePhone(ResolvePhoneArguments{Phone: "+447700900123"}); err == nil || !strings.Contains(err.Error(), "privacy") {
		t.Fatalf("want friendly not-found error, got %v", err)
	}

	// The next lookup comes too soon: refused before any Telegram request.
	if _, err := c.ResolvePhone(ResolvePhoneArguments{Phone: "+447700900124"}); err == nil || !strings.Contains(err.Error(), "spaced") {
		t.Fatalf("want spacing refusal, got %v", err)
	}

	c.SetPhoneLookupsPerDay(0)
	if _, err := c.ResolvePhone(ResolvePhoneArguments{Phone: "+447700900125"}); err == nil || !strings.Contains(err.Error(), "disabled") {
		t.Fatalf("want disabled refusal, got %v", err)
	}
}

func TestPhoneCapPersistsAndLimitsPerDay(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// Loading on restart uses the real clock, so the test starts now.
	now := time.Now().Truncate(time.Second)
	p, err := newPhoneCap(db, kernel.DefaultAccount, 2)
	if err != nil {
		t.Fatal(err)
	}
	p.now = func() time.Time { return now }
	if p.Take() != nil {
		t.Fatal("first lookup must pass")
	}
	now = now.Add(time.Minute)
	if p.Take() != nil {
		t.Fatal("second lookup must pass")
	}

	// A restart reloads the attempts of the last 24 hours.
	p2, err := newPhoneCap(db, kernel.DefaultAccount, 2)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	p2.now = func() time.Time { return now }
	if err := p2.Take(); err == nil || !strings.Contains(err.Error(), "per 24 hours") {
		t.Fatalf("daily cap must survive a restart, got %v", err)
	}
	now = now.Add(24 * time.Hour)
	if p2.Take() != nil {
		t.Fatal("a day later the lookup must pass again")
	}
}

func TestGetBlockedUsers(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.ContactsGetBlockedRequest{Limit: 100}).ThenResult(&tg.ContactsBlockedSlice{
		Count:   150,
		Blocked: []tg.PeerBlocked{{PeerID: &tg.PeerUser{UserID: 1}, Date: 1_700_000_000}},
		Users:   []tg.UserClass{kerneltest.TestUser(1, 11, "Spammer", "spam")},
	})
	rsp, err := c.GetBlockedUsers(BlockedArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[BlockedResponse](t, rsp.Content[0].TextContent.Text)
	if got.Total != 150 || len(got.Results) != 1 || got.Results[0].Peer.Username != "spam" || got.Results[0].BlockedAt == "" {
		t.Fatalf("%+v", got)
	}
}

func TestExportContacts(t *testing.T) {
	c, mock := newMockClient(t)
	dir := t.TempDir()
	c.SetExportDir(dir)
	mock.ExpectCall(&tg.ContactsGetContactsRequest{}).ThenResult(contactsResult())

	rsp, err := c.ExportContacts(ExportContactsArguments{Format: "csv", File: "c.csv"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ExportContactsResponse](t, rsp.Content[0].TextContent.Text); got.Contacts != 3 {
		t.Fatalf("%+v", got)
	}
	data, err := os.ReadFile(filepath.Join(dir, "c.csv"))
	if err != nil || !strings.Contains(string(data), "380671112233") || strings.Count(string(data), "\n") != 4 {
		t.Fatalf("%q %v", data, err)
	}
	if _, err := c.ExportContacts(ExportContactsArguments{Format: "vcf"}); err == nil {
		t.Fatal("unknown format must fail")
	}
}

func TestContactsCacheExpires(t *testing.T) {
	c, mock := newMockClient(t)
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	c.contacts.now = func() time.Time { return now }

	mock.ExpectCall(&tg.ContactsGetContactsRequest{}).ThenResult(contactsResult())
	for i := 0; i < 3; i++ {
		if _, err := c.GetDirectChatByContact(ContactQueryArguments{Query: "zzz"}); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(contactsTTL + time.Second)
	mock.ExpectCall(&tg.ContactsGetContactsRequest{}).ThenResult(contactsResult())
	if _, err := c.SearchContacts(SearchContactsArguments{Query: "ann"}); err != nil {
		t.Fatal(err)
	}
}
