package contacts

import (
	"strings"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

func TestPhoneCapTakeN(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	p := &phoneCap{perDay: 5, now: func() time.Time { return now }}
	if err := p.takeN(6); err == nil {
		t.Fatal("more than the daily cap must fail")
	}
	if err := p.takeN(3); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if err := p.takeN(3); err == nil || !strings.Contains(err.Error(), "2 phone lookups left") {
		t.Fatalf("want 2 left, got %v", err)
	}
	if err := p.takeN(2); err != nil {
		t.Fatal(err)
	}
	if len(p.attempts) != 5 {
		t.Fatalf("attempts %d", len(p.attempts))
	}
}

func TestBlockAndDeleteContact(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k"})
	mock.ExpectCall(&tg.ContactsBlockRequest{ID: &tg.InputPeerUser{UserID: 7, AccessHash: 70}}).ThenTrue()
	if _, err := c.BlockUser(BlockArguments{User: "@anna_k"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.ContactsUnblockRequest{ID: &tg.InputPeerUser{UserID: 7, AccessHash: 70}}).ThenTrue()
	if _, err := c.UnblockUser(BlockArguments{User: "@anna_k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.BlockUser(BlockArguments{User: "me"}); err == nil {
		t.Fatal("blocking yourself must fail")
	}
	if _, err := c.BlockUser(BlockArguments{User: "cht[2]"}); err == nil {
		t.Fatal("a group is not a user")
	}

	mock.ExpectCall(&tg.ContactsDeleteContactsRequest{ID: []tg.InputUserClass{&tg.InputUser{UserID: 7, AccessHash: 70}}}).ThenResult(&tg.Updates{})
	if _, err := c.DeleteContact(DeleteContactArguments{Users: []string{"anna_k"}}); err != nil {
		t.Fatal(err)
	}
}

func TestImportContacts(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetPhoneLookupsPerDay(10)
	bad := [][]ImportContact{
		{{Phone: "12", FirstName: "A"}},
		{{Phone: "+380501234567", FirstName: ""}},
		{{Phone: "+380501234567", FirstName: "A"}, {Phone: "+38 050 123 45 67", FirstName: "B"}},
	}
	for i, b := range bad {
		if _, err := c.ImportContacts(ImportContactsArguments{Contacts: b}); err == nil {
			t.Errorf("case %d must fail before any request", i)
		}
	}

	var clientIDs []int64
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.ContactsImportContactsRequest)
		if !ok || len(r.Contacts) != 2 {
			t.Fatalf("unexpected %#v", b)
		}
		for _, ct := range r.Contacts {
			clientIDs = append(clientIDs, ct.ClientID)
		}
	}).ThenResult(&tg.ContactsImportedContacts{Users: []tg.UserClass{&tg.User{ID: 7, AccessHash: 70, FirstName: "Anna"}}})

	rsp, err := c.ImportContacts(ImportContactsArguments{Contacts: []ImportContact{
		{Phone: "+380501234567", FirstName: "Anna"}, {Phone: "+380507654321", FirstName: "Bob"}}})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing was imported (the mock's Imported is empty): both numbers are reported as not found.
	if got := kerneltest.Decode[ImportContactsResponse](t, rsp.Content[0].TextContent.Text); len(got.NotFound) != 2 || len(got.Added) != 0 {
		t.Fatalf("%+v", got)
	}
	if len(c.phones.attempts) != 2 {
		t.Fatalf("two numbers must count as two lookups, got %d", len(c.phones.attempts))
	}
}
