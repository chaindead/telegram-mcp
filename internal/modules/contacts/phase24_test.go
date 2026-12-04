package contacts

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestAliases(t *testing.T) {
	c, _ := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k", Title: "Anna"})
	for _, bad := range []string{"me", "-1001", "@x", "", strings.Repeat("a", 33)} {
		if _, err := c.SetContactAlias(SetAliasArguments{Alias: bad, User: "anna_k"}); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if _, err := c.SetContactAlias(SetAliasArguments{Alias: "Sister", User: "anna_k"}); err != nil {
		t.Fatal(err)
	}

	// The alias now works wherever a chat name does, case-insensitively.
	p, err := c.ResolvePeerRaw(t.Context(), nil, "sister")
	if err != nil {
		t.Fatal(err)
	}
	if u, ok := p.(*tg.InputPeerUser); !ok || u.UserID != 7 || u.AccessHash != 70 {
		t.Fatalf("%#v", p)
	}

	rsp, _ := c.ListContactAliases(kernel.EmptyArguments{})
	if got := kerneltest.Decode[AliasListResponse](t, rsp.Content[0].TextContent.Text); len(got.Results) != 1 || got.Results[0].Title != "Anna" {
		t.Fatalf("%+v", got)
	}
	if _, err := c.DeleteContactAlias(AliasArguments{Alias: "SISTER"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.DeleteContactAlias(AliasArguments{Alias: "sister"}); err == nil {
		t.Fatal("deleting twice must fail")
	}
}

func TestAliasesPersist(t *testing.T) {
	s, err := kernel.OpenSQLiteSession(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := newAliasStore(s.DB, kernel.DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Set(ContactAlias{Alias: "Boss", Chat: "usr[1:2]"}); err != nil {
		t.Fatal(err)
	}
	b, err := newAliasStore(s.DB, kernel.DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := b.Lookup("boss"); !ok || got.Chat != "usr[1:2]" {
		t.Fatalf("%+v %v", got, ok)
	}
}

func TestAddContact(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.AddContact(AddContactArguments{FirstName: "A"}); err == nil {
		t.Fatal("neither user nor phone must fail")
	}
	if _, err := c.AddContact(AddContactArguments{User: "me", FirstName: "A"}); err == nil {
		t.Fatal("adding yourself must fail")
	}

	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k"})
	mock.ExpectCall(&tg.ContactsAddContactRequest{ID: &tg.InputUser{UserID: 7, AccessHash: 70}, FirstName: "Anna", LastName: "K"}).
		ThenResult(&tg.Updates{Users: []tg.UserClass{&tg.User{ID: 7, AccessHash: 70, FirstName: "Anna", Username: "anna_k"}}})
	rsp, err := c.AddContact(AddContactArguments{User: "@anna_k", FirstName: "Anna", LastName: "K"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[ContactInfo](t, rsp.Content[0].TextContent.Text); got.ChatID != 7 {
		t.Fatalf("%+v", got)
	}

	// By phone: subject to the daily phone cap.
	c.SetPhoneLookupsPerDay(0)
	if _, err := c.AddContact(AddContactArguments{Phone: "+380501234567", FirstName: "X"}); err == nil {
		t.Fatal("phone cap 0 must refuse")
	}
}
