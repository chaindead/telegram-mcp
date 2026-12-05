package chats

import (
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestDeleteFolder(t *testing.T) {
	c, mock := newMockClient(t)
	shared := &tg.DialogFilterChatlist{ID: 4, Title: tg.TextWithEntities{Text: "News"}}
	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder(), shared))
	mock.ExpectCall(&tg.MessagesUpdateDialogFilterRequest{ID: 2}).ThenTrue()
	if _, err := c.DeleteFolder(DeleteFolderArguments{Folder: "work"}); err != nil {
		t.Fatal(err)
	}
	mock.ExpectCall(&tg.MessagesGetDialogFiltersRequest{}).ThenResult(filtersResult(workFolder(), shared))
	if _, err := c.DeleteFolder(DeleteFolderArguments{Folder: "News"}); err == nil || !strings.Contains(err.Error(), "shared") {
		t.Fatalf("shared folder: %v", err)
	}
}
