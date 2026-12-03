package tg

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

func filtersResult(filters ...tg.DialogFilterClass) *tg.MessagesDialogFilters {
	return &tg.MessagesDialogFilters{Filters: append([]tg.DialogFilterClass{&tg.DialogFilterDefault{}}, filters...)}
}

func workFolder() *tg.DialogFilter {
	return &tg.DialogFilter{ID: 2, Title: tg.TextWithEntities{Text: "Work"}, Groups: true}
}

func TestNextFolderIDFillsGaps(t *testing.T) {
	fs := []folder{{raw: &tg.DialogFilter{ID: 2}}, {raw: &tg.DialogFilter{ID: 255}}, {raw: &tg.DialogFilter{ID: 3}}}
	if id := nextFolderID(fs); id != 4 {
		t.Fatalf("want 4, got %d", id)
	}
}

func TestApplyRules(t *testing.T) {
	f := &tg.DialogFilter{Bots: true}
	if err := applyRules(f, []string{"contacts", " Channels ", "exclude_read"}); err != nil {
		t.Fatal(err)
	}
	if !f.Contacts || !f.Broadcasts || !f.ExcludeRead || f.Bots {
		t.Fatalf("%+v", f)
	}
	if err := applyRules(f, []string{"everything"}); err == nil {
		t.Fatal("unknown rule must fail")
	}
	if hasContent(&tg.DialogFilter{ExcludeMuted: true}) {
		t.Fatal("exclude rules alone are not content")
	}
}

func TestCreateFolder(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.CreateFolder(CreateFolderArguments{Title: "Empty"}); err == nil {
		t.Fatal("a folder without chats or rules must fail before any request")
	}
	if _, err := c.CreateFolder(CreateFolderArguments{Title: "Far too long title", Rules: []string{"bots"}}); err == nil {
		t.Fatal("long title must fail")
	}

	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder()))
	if _, err := c.CreateFolder(CreateFolderArguments{Title: "work", Rules: []string{"bots"}}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate title: %v", err)
	}

	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder()))
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.MessagesUpdateDialogFilterRequest)
		f, _ := r.Filter.(*tg.DialogFilter)
		if !ok || r.ID != 3 || f == nil || f.Title.Text != "Bots" || !f.Bots || len(f.IncludePeers) != 1 {
			t.Fatalf("unexpected %#v", b)
		}
	}).ThenTrue()
	rsp, err := c.CreateFolder(CreateFolderArguments{Title: " Bots ", Rules: []string{"bots"}, Chats: []string{"me"}})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode[FolderInfo](t, rsp.Content[0].TextContent.Text); got.ID != 3 || got.Rules[0] != "bots" {
		t.Fatalf("%+v", got)
	}
}

func TestUpdateFolder(t *testing.T) {
	c, mock := newMockClient(t)
	if _, err := c.UpdateFolder(UpdateFolderArguments{Folder: "Work"}); err == nil {
		t.Fatal("nothing to change must fail")
	}

	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder()))
	if _, err := c.UpdateFolder(UpdateFolderArguments{Folder: "Work", ClearRules: true}); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("clearing the only rule must fail: %v", err)
	}

	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder()))
	mock.ExpectFunc(func(b bin.Encoder) {
		r := b.(*tg.MessagesUpdateDialogFilterRequest)
		f := r.Filter.(*tg.DialogFilter)
		if r.ID != 2 || f.Title.Text != "Job" || f.Emoticon != "💼" || !f.Groups {
			t.Fatalf("unexpected %#v", f)
		}
	}).ThenTrue()
	if _, err := c.UpdateFolder(UpdateFolderArguments{Folder: "2", Title: "Job", Emoticon: "💼"}); err != nil {
		t.Fatal(err)
	}
}

func TestReorderFolders(t *testing.T) {
	c, mock := newMockClient(t)
	home := &tg.DialogFilter{ID: 3, Title: tg.TextWithEntities{Text: "Home"}, Contacts: true}
	news := &tg.DialogFilter{ID: 4, Title: tg.TextWithEntities{Text: "News"}, Broadcasts: true}
	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder(), home, news))
	mock.ExpectCall(&tg.MessagesUpdateDialogFiltersOrderRequest{Order: []int{4, 2, 3}}).ThenTrue()
	if _, err := c.ReorderFolders(ReorderFoldersArguments{Order: []string{"news"}}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder()))
	if _, err := c.ReorderFolders(ReorderFoldersArguments{Order: []string{"Work", "2"}}); err == nil {
		t.Fatal("a folder listed twice must fail")
	}
}

func TestAliases(t *testing.T) {
	c, _ := newMockClient(t)
	c.peers.put(Peer{Kind: PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k", Title: "Anna"})
	for _, bad := range []string{"me", "-1001", "@x", "", strings.Repeat("a", 33)} {
		if _, err := c.SetContactAlias(SetAliasArguments{Alias: bad, User: "anna_k"}); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if _, err := c.SetContactAlias(SetAliasArguments{Alias: "Sister", User: "anna_k"}); err != nil {
		t.Fatal(err)
	}

	// The alias now works wherever a chat name does, case-insensitively.
	p, err := c.resolvePeerRaw(t.Context(), nil, "sister")
	if err != nil {
		t.Fatal(err)
	}
	if u, ok := p.(*tg.InputPeerUser); !ok || u.UserID != 7 || u.AccessHash != 70 {
		t.Fatalf("%#v", p)
	}

	rsp, _ := c.ListContactAliases(EmptyArguments{})
	if got := decode[AliasListResponse](t, rsp.Content[0].TextContent.Text); len(got.Results) != 1 || got.Results[0].Title != "Anna" {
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
	s, err := OpenSQLiteSession(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	a, err := newAliasStore(s.db, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.set(ContactAlias{Alias: "Boss", Chat: "usr[1:2]"}); err != nil {
		t.Fatal(err)
	}
	b, err := newAliasStore(s.db, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := b.lookup("boss"); !ok || got.Chat != "usr[1:2]" {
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

	c.peers.put(Peer{Kind: PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k"})
	mock.ExpectCall(&tg.ContactsAddContactRequest{ID: &tg.InputUser{UserID: 7, AccessHash: 70}, FirstName: "Anna", LastName: "K"}).
		ThenResult(&tg.Updates{Users: []tg.UserClass{&tg.User{ID: 7, AccessHash: 70, FirstName: "Anna", Username: "anna_k"}}})
	rsp, err := c.AddContact(AddContactArguments{User: "@anna_k", FirstName: "Anna", LastName: "K"})
	if err != nil {
		t.Fatal(err)
	}
	if got := decode[ContactInfo](t, rsp.Content[0].TextContent.Text); got.ChatID != 7 {
		t.Fatalf("%+v", got)
	}

	// By phone: subject to the daily phone cap.
	c.SetPhoneLookupsPerDay(0)
	if _, err := c.AddContact(AddContactArguments{Phone: "+380501234567", FirstName: "X"}); err == nil {
		t.Fatal("phone cap 0 must refuse")
	}
}
