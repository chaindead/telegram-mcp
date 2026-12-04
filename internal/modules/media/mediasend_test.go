package media

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/bin"
	"github.com/gotd/td/tg"
)

func TestUploadPathStaysInFolder(t *testing.T) {
	c, dir := uploadClient(t)
	outside := t.TempDir()
	kerneltest.WriteFile(t, filepath.Join(outside, "secret.txt"), 10)
	kerneltest.WriteFile(t, filepath.Join(dir, "ok.jpg"), 10)
	kerneltest.WriteFile(t, filepath.Join(dir, "sub", "a.pdf"), 10)
	kerneltest.WriteFile(t, filepath.Join(dir, "big.zip"), 2<<20)
	kerneltest.WriteFile(t, filepath.Join(dir, "empty.txt"), 0)
	if err := os.Symlink(filepath.Join(outside, "secret.txt"), filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}

	for _, good := range []string{"ok.jpg", "sub/a.pdf", filepath.Join(dir, "ok.jpg")} {
		if _, err := c.UploadPath(good); err != nil {
			t.Errorf("%s: %v", good, err)
		}
	}
	bad := map[string]string{
		"../" + filepath.Base(outside) + "/secret.txt": "outside",
		filepath.Join(outside, "secret.txt"):           "outside",
		"link.txt":                                     "outside",
		"big.zip":                                      "limit",
		"empty.txt":                                    "empty",
		"sub":                                          "regular",
		"missing.png":                                  "not found",
	}
	for name, want := range bad {
		if _, err := c.UploadPath(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %q, got %v", name, want, err)
		}
	}

	var none kernel.Client
	if _, err := none.UploadPath("ok.jpg"); err == nil {
		t.Error("no upload folder must refuse")
	}
}

func TestBuildMedia(t *testing.T) {
	f := &tg.InputFile{ID: 1, Parts: 1, Name: "x"}
	if m, _ := buildMedia(f, "a.JPG", kindAuto); m.TypeID() != tg.InputMediaUploadedPhotoTypeID {
		t.Errorf("jpg: %T", m)
	}
	m, _ := buildMedia(f, "a.jpg", kindDocument)
	if d, ok := m.(*tg.InputMediaUploadedDocument); !ok || !d.ForceFile || d.MimeType != "image/jpeg" {
		t.Errorf("as document: %#v", m)
	}
	m, _ = buildMedia(f, "clip.mp4", kindAuto)
	if d := m.(*tg.InputMediaUploadedDocument); len(d.Attributes) != 2 || d.Attributes[1].TypeID() != tg.DocumentAttributeVideoTypeID {
		t.Errorf("video: %#v", d.Attributes)
	}
	m, _ = buildMedia(f, "v.ogg", kindVoice)
	if a, ok := m.(*tg.InputMediaUploadedDocument).Attributes[0].(*tg.DocumentAttributeAudio); !ok || !a.Voice {
		t.Error("voice attribute missing")
	}
	if _, err := buildMedia(f, "v.mp3", kindVoice); err == nil {
		t.Error("mp3 voice must fail")
	}
	if _, err := buildMedia(f, "a.png", kindGIF); err == nil {
		t.Error("png gif must fail")
	}
	if _, err := buildMedia(f, "a.png", kindSticker); err == nil {
		t.Error("png sticker must fail")
	}
}

func TestPickSticker(t *testing.T) {
	set := &tg.MessagesStickerSet{
		Packs:     []tg.StickerPack{{Emoticon: "👍", Documents: []int64{2}}},
		Documents: []tg.DocumentClass{&tg.Document{ID: 1}, &tg.Document{ID: 2}},
	}
	if d, err := pickSticker(set, "👍", 0); err != nil || d.ID != 2 {
		t.Errorf("by emoji: %v %v", d, err)
	}
	if d, err := pickSticker(set, "", 0); err != nil || d.ID != 1 {
		t.Errorf("by index: %v %v", d, err)
	}
	if _, err := pickSticker(set, "🔥", 0); err == nil {
		t.Error("missing emoji")
	}
	if _, err := pickSticker(set, "", 5); err == nil {
		t.Error("index out of range")
	}
}

func TestSendFileUploadsThenSends(t *testing.T) {
	c, mock := enabledMock(t, 20)
	dir := t.TempDir()
	c.SetUploadDir(dir, 1)
	kerneltest.WriteFile(t, filepath.Join(dir, "pic.png"), 100)

	mock.ExpectFunc(func(b bin.Encoder) {
		if r, ok := b.(*tg.UploadSaveFilePartRequest); !ok || len(r.Bytes) != 100 {
			t.Fatalf("want one file part, got %#v", b)
		}
	}).ThenTrue()
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.MessagesSendMediaRequest)
		if !ok || r.Message != "hello" || r.Media.TypeID() != tg.InputMediaUploadedPhotoTypeID {
			t.Fatalf("unexpected %#v", b)
		}
	}).ThenResult(&tg.UpdateShortSentMessage{ID: 42})

	rsp, err := c.SendFile(SendFileArguments{Chat: "me", File: "pic.png", Caption: "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[MediaSentResponse](t, rsp.Content[0].TextContent.Text); got.MessageID != 42 || got.Bytes != 100 {
		t.Fatalf("%+v", got)
	}
	if len(c.Sends.Recent) != 1 {
		t.Fatal("a file must count as a send")
	}

	// Outside the folder: refused before any request.
	if _, err := c.SendFile(SendFileArguments{Chat: "me", File: "../x.png"}); err == nil {
		t.Fatal("path outside the folder must fail")
	}
}

func TestSendAlbum(t *testing.T) {
	c, mock := enabledMock(t, 20)
	dir := t.TempDir()
	c.SetUploadDir(dir, 1)
	kerneltest.WriteFile(t, filepath.Join(dir, "a.jpg"), 10)
	kerneltest.WriteFile(t, filepath.Join(dir, "b.jpg"), 20)

	for i := int64(1); i <= 2; i++ {
		mock.ExpectFunc(func(b bin.Encoder) {
			if _, ok := b.(*tg.UploadSaveFilePartRequest); !ok {
				t.Fatalf("want file part, got %T", b)
			}
		}).ThenTrue()
		mock.ExpectFunc(func(b bin.Encoder) {
			if _, ok := b.(*tg.MessagesUploadMediaRequest); !ok {
				t.Fatalf("want uploadMedia, got %T", b)
			}
		}).ThenResult(&tg.MessageMediaPhoto{Photo: &tg.Photo{ID: i, AccessHash: i, FileReference: []byte{1}}})
	}
	mock.ExpectFunc(func(b bin.Encoder) {
		r, ok := b.(*tg.MessagesSendMultiMediaRequest)
		if !ok || len(r.MultiMedia) != 2 || r.MultiMedia[0].Message != "trip" || r.MultiMedia[1].Message != "" {
			t.Fatalf("unexpected %#v", b)
		}
		if p, ok := r.MultiMedia[1].Media.(*tg.InputMediaPhoto); !ok || p.ID.(*tg.InputPhoto).ID != 2 {
			t.Fatalf("second item %#v", r.MultiMedia[1].Media)
		}
	}).ThenResult(&tg.Updates{})

	if _, err := c.SendAlbum(SendAlbumArguments{Chat: "me", Files: []string{"a.jpg", "b.jpg"}, Caption: "trip"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SendAlbum(SendAlbumArguments{Chat: "me", Files: []string{"a.jpg"}}); err == nil {
		t.Fatal("one file is not an album")
	}
}

func TestListUploadFiles(t *testing.T) {
	c, dir := uploadClient(t)
	kerneltest.WriteFile(t, filepath.Join(dir, "b.png"), 3)
	kerneltest.WriteFile(t, filepath.Join(dir, "a", "c.pdf"), 3)
	kerneltest.WriteFile(t, filepath.Join(dir, ".hidden"), 3)
	kerneltest.WriteFile(t, filepath.Join(dir, ".git", "x"), 3)

	rsp, err := c.ListUploadFiles(kernel.EmptyArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[UploadFilesResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Files) != 2 || got.Files[0].File != filepath.Join("a", "c.pdf") || got.Files[1].Type != "image/png" {
		t.Fatalf("%+v", got.Files)
	}
}
