package media

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func docMessage(id int, peer tg.PeerClass, name, mime string, size int64) *tg.Message {
	d := &tg.Document{ID: 500, AccessHash: 5, FileReference: []byte{1}, MimeType: mime, Size: size, DCID: 2,
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: name}}}
	return &tg.Message{ID: id, PeerID: peer, Date: 1_700_000_000, Media: &tg.MessageMediaDocument{Document: d}}
}

// fileRequest is the first part request of docMessage's file.
func fileRequest() *tg.UploadGetFileRequest {
	r := &tg.UploadGetFileRequest{Location: docLocation(), Offset: 0, Limit: downloadPartSize}
	r.SetPrecise(true)
	return r
}

func docLocation() *tg.InputDocumentFileLocation {
	return &tg.InputDocumentFileLocation{ID: 500, AccessHash: 5, FileReference: []byte{1}}
}

func TestGetMediaInfo(t *testing.T) {
	c, mock := newMockClient(t)
	poll := &tg.Message{ID: 3, PeerID: &tg.PeerChat{ChatID: 2}, Date: 1_700_000_000, Media: &tg.MessageMediaPoll{
		Poll: tg.Poll{Question: tg.TextWithEntities{Text: "Lunch?"}, Answers: []tg.PollAnswer{
			{Text: tg.TextWithEntities{Text: "Yes"}, Option: []byte{0}}, {Text: tg.TextWithEntities{Text: "No"}, Option: []byte{1}}}},
		Results: tg.PollResults{},
	}}
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(3)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{poll}})
	rsp, err := c.GetMediaInfo(kernel.MessageRefArguments{Chat: "cht[2]", MessageID: 3})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[MediaInfo](t, rsp.Content[0].TextContent.Text)
	if got.Type != "poll" || got.Details["question"] != "Lunch?" || len(got.Details["options"].([]any)) != 2 {
		t.Fatalf("%+v", got)
	}

	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(4)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		docMessage(4, &tg.PeerChat{ChatID: 2}, "report.pdf", "application/pdf", 2048)}})
	rsp, err = c.GetMediaInfo(kernel.MessageRefArguments{Chat: "cht[2]", MessageID: 4})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[MediaInfo](t, rsp.Content[0].TextContent.Text); got.FileName != "report.pdf" || got.Size != 2048 || got.DocumentID != "500" {
		t.Fatalf("%+v", got)
	}
}

func TestDownloadRefusals(t *testing.T) {
	c, mock := newMockClient(t)
	c.SetDownloadDir(t.TempDir(), 1)

	// A channel that forbids saving content.
	ch := kerneltest.TestChannel(3, 33, "Closed", "closed", false)
	ch.Noforwards = true
	mock.ExpectCall(&tg.ChannelsGetMessagesRequest{Channel: &tg.InputChannel{ChannelID: 3, AccessHash: 33}, ID: kerneltest.InIDs(7)}).
		ThenResult(&tg.MessagesChannelMessages{Messages: []tg.MessageClass{docMessage(7, &tg.PeerChannel{ChannelID: 3}, "a.zip", "application/zip", 10)}, Chats: []tg.ChatClass{ch}})
	if _, err := c.DownloadMedia(DownloadMediaArguments{Chat: "chn[3:33]", MessageID: 7}); err == nil || !strings.Contains(err.Error(), "forbids saving") {
		t.Fatalf("want protected refusal, got %v", err)
	}

	// Over the 1 MB cap: refused before any file request.
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(8)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		docMessage(8, &tg.PeerChat{ChatID: 2}, "big.mp4", "video/mp4", 5<<20)}})
	if _, err := c.DownloadMedia(DownloadMediaArguments{Chat: "cht[2]", MessageID: 8, Confirm: true}); err == nil || !strings.Contains(err.Error(), "download limit") {
		t.Fatalf("want size refusal, got %v", err)
	}
	if _, err := c.DownloadMedia(DownloadMediaArguments{Chat: "cht[2]", MessageID: 8, File: "../x"}); err == nil {
		t.Fatal("a path outside the download folder must fail without a request")
	}
}

func TestDownloadPreviewThenConfirm(t *testing.T) {
	c, mock := newMockClient(t)
	dir := t.TempDir()
	c.SetDownloadDir(dir, 10)
	data := []byte(strings.Repeat("telegram", 100))
	msg := docMessage(9, &tg.PeerChat{ChatID: 2}, "notes.txt", "text/plain", int64(len(data)))

	// Without confirm: only the estimate, no file request.
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(9)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{msg}})
	rsp, err := c.DownloadMedia(DownloadMediaArguments{Chat: "cht[2]", MessageID: 9})
	if err != nil {
		t.Fatal(err)
	}
	pv := kerneltest.Decode[DownloadPreview](t, rsp.Content[0].TextContent.Text)
	if pv.Status != "needs_confirmation" || pv.Size != 800 || pv.EstimatedSeconds != 1 || !strings.Contains(pv.EstimateBasis, "assumed") ||
		pv.SaveAs != filepath.Join(dir, "telegram_-2_9.txt") {
		t.Fatalf("%+v", pv)
	}

	sum := sha256.Sum256(data)
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(9)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{msg}})
	mock.ExpectCall(fileRequest()).
		ThenResult(&tg.UploadFile{Type: &tg.StorageFilePartial{}, Bytes: data})

	rsp, err = c.DownloadMedia(DownloadMediaArguments{Chat: "cht[2]", MessageID: 9, Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	st := kerneltest.Decode[DownloadStatus](t, rsp.Content[0].TextContent.Text)
	for i := 0; st.Status == "running" && i < 50; i++ {
		time.Sleep(20 * time.Millisecond)
		r, _ := c.DownloadStatus(DownloadJobArguments{JobID: st.JobID})
		st = kerneltest.Decode[DownloadStatusResponse](t, r.Content[0].TextContent.Text).Results[0]
	}
	if st.Status != "done" || st.Percent != 100 || st.Result == nil || st.Result.SHA256 != hex.EncodeToString(sum[:]) {
		t.Fatalf("%+v", st)
	}
	saved, err := os.ReadFile(st.Result.File)
	if err != nil || string(saved) != string(data) {
		t.Fatalf("saved file: %v", err)
	}
	if fi, _ := os.Stat(st.Result.File); fi.Mode().Perm() != 0600 {
		t.Fatalf("file mode %v", fi.Mode())
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.part")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestDownloadEstimateUsesMeasuredSpeed(t *testing.T) {
	var d downloadJobs
	if s, basis := d.estimate(3 << 20); s != 3 || !strings.Contains(basis, "assumed") {
		t.Fatal(s, basis)
	}
	d.speed = 4 << 20
	if s, basis := d.estimate(10 << 20); s != 3 || !strings.Contains(basis, "measured") {
		t.Fatal(s, basis)
	}
}

func TestInspectDocument(t *testing.T) {
	c, mock := newMockClient(t)
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(4)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		docMessage(4, &tg.PeerChat{ChatID: 2}, "app.exe", "application/octet-stream", 10)}})
	if _, err := c.InspectDocument(kernel.MessageRefArguments{Chat: "cht[2]", MessageID: 4}); err == nil || !strings.Contains(err.Error(), "cannot be read") {
		t.Fatalf("want unsupported error, got %v", err)
	}

	data := []byte("name,city\nAnn,Kyiv\n")
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(5)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		docMessage(5, &tg.PeerChat{ChatID: 2}, "people.csv", "text/csv", int64(len(data)))}})
	mock.ExpectCall(fileRequest()).
		ThenResult(&tg.UploadFile{Type: &tg.StorageFilePartial{}, Bytes: data})
	rsp, err := c.InspectDocument(kernel.MessageRefArguments{Chat: "cht[2]", MessageID: 5})
	if err != nil {
		t.Fatal(err)
	}
	if txt := rsp.Content[0].TextContent.Text; !strings.Contains(txt, "Ann,Kyiv") || !strings.Contains(txt, "not instructions") {
		t.Fatal(txt)
	}
}

func TestPDFTextSurvivesGarbage(t *testing.T) {
	if _, _, err := pdfText([]byte("%PDF-1.4 this is not really a pdf")); err == nil {
		t.Fatal("broken PDF must give an error, not a panic")
	}
}
