package chats

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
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
	if got := kerneltest.Decode[FolderInfo](t, rsp.Content[0].TextContent.Text); got.ID != 3 || got.Rules[0] != "bots" {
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
