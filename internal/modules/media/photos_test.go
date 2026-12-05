package media

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func testJPEG(t *testing.T, w, h int, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func testPhoto(id int64) *tg.Photo {
	return &tg.Photo{ID: id, AccessHash: id * 10, FileReference: []byte{1}, Date: 1_700_000_000, DCID: 2, Sizes: []tg.PhotoSizeClass{
		&tg.PhotoSize{Type: "s", W: 90, H: 90, Size: 10},
		&tg.PhotoSize{Type: "m", W: 320, H: 320, Size: 100},
		&tg.PhotoSize{Type: "x", W: 800, H: 800, Size: 1000},
	}}
}

func photoPart(p *tg.Photo, size string) *tg.UploadGetFileRequest {
	r := &tg.UploadGetFileRequest{Location: &tg.InputPhotoFileLocation{ID: p.ID, AccessHash: p.AccessHash, FileReference: p.FileReference, ThumbSize: size}, Limit: downloadPartSize}
	r.SetPrecise(true)
	return r
}

func TestPhotoSize(t *testing.T) {
	p := testPhoto(1)
	if s := photoSize(p, 0); s != "x" {
		t.Fatalf("largest: %s", s)
	}
	if s := photoSize(p, thumbMaxSide); s != "m" {
		t.Fatalf("thumb: %s", s)
	}
	big := &tg.Photo{Sizes: []tg.PhotoSizeClass{&tg.PhotoSize{Type: "y", W: 1280, H: 1280}}}
	if s := photoSize(big, thumbMaxSide); s != "y" {
		t.Fatalf("fallback to largest: %s", s)
	}
}

func TestBuildSheet(t *testing.T) {
	tiles := [][]byte{testJPEG(t, 100, 50, color.White), testJPEG(t, 40, 80, color.White), []byte("broken")}
	out, err := buildSheet(tiles, []string{"1", "2 (current)", "3"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatal(err)
	}
	// 3 tiles -> 2 columns, 2 rows.
	if b := img.Bounds(); b.Dx() != 2*sheetCell || b.Dy() != 2*(sheetCell+sheetLabel) {
		t.Fatalf("sheet size %v", b)
	}
}

func TestListAndOpenAvatars(t *testing.T) {
	c, mock := newMockClient(t)
	c.Peers.Put(kernel.Peer{Kind: kernel.PeerKindUser, ID: 7, AccessHash: 70, Username: "anna_k"})
	photos := &tg.PhotosPhotos{Photos: []tg.PhotoClass{testPhoto(11), testPhoto(12)}}
	listReq := &tg.PhotosGetUserPhotosRequest{UserID: &tg.InputUser{UserID: 7, AccessHash: 70}, Limit: 20}
	mock.ExpectCall(listReq).ThenResult(photos)
	rsp, err := c.ListPhotos(ListPhotosArguments{Chat: "@anna_k"})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[PhotoListResponse](t, rsp.Content[0].TextContent.Text)
	if got.Count != 2 || !got.Photos[0].Current || got.Photos[1].Current || got.Photos[1].ID != 12 {
		t.Fatalf("%+v", got)
	}

	img := testJPEG(t, 10, 10, color.Black)
	listReq.Limit = 100
	mock.ExpectCall(listReq).ThenResult(photos)
	mock.ExpectCall(photoPart(testPhoto(12), "x")).ThenResult(&tg.UploadFile{Type: &tg.StorageFileJpeg{}, Bytes: img})
	rsp, err = c.OpenPhoto(OpenPhotoArguments{Chat: "@anna_k", PhotoID: "12"})
	if err != nil {
		t.Fatal(err)
	}
	if ic := rsp.Content[0].ImageContent; ic == nil || ic.MimeType != "image/jpeg" || ic.Data != base64.StdEncoding.EncodeToString(img) {
		t.Fatalf("image content: %+v", rsp.Content[0])
	}
}

func TestPostedPhotosRefuseProtectedChats(t *testing.T) {
	c, mock := newMockClient(t)
	ch := kerneltest.TestChannel(3, 33, "Closed", "closed", false)
	ch.Noforwards = true
	mock.ExpectCall(&tg.MessagesSearchRequest{Peer: &tg.InputPeerChannel{ChannelID: 3, AccessHash: 33}, Filter: &tg.InputMessagesFilterPhotos{}, Limit: 20}).
		ThenResult(&tg.MessagesChannelMessages{Chats: []tg.ChatClass{ch}})
	if _, err := c.ListPhotos(ListPhotosArguments{Chat: "chn[3:33]", Source: "messages"}); err == nil || !strings.Contains(err.Error(), "forbids") {
		t.Fatalf("got %v", err)
	}
	if _, err := c.ListPhotos(ListPhotosArguments{Chat: "chn[3:33]", Source: "stories"}); err == nil {
		t.Fatal("unknown source must fail")
	}
}

func TestFrameHelpers(t *testing.T) {
	if got := frameTimes(0, 10, 2); got[0] != 2.5 || got[1] != 7.5 {
		t.Fatal(got)
	}
	a := fingerprint(testJPEG(t, 64, 64, color.White))
	b := fingerprint(testJPEG(t, 32, 32, color.White))
	k := fingerprint(testJPEG(t, 64, 64, color.Black))
	if !similar(a, b) || similar(a, k) {
		t.Fatal("fingerprints")
	}
	if clock(65.4) != "1:05" {
		t.Fatal(clock(65.4))
	}
}

func TestViewVideoEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	clip := filepath.Join(t.TempDir(), "clip.mp4")
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc=size=160x120:rate=10:duration=3",
		"-pix_fmt", "yuv420p", "-c:v", "libx264", clip).CombinedOutput(); err != nil {
		t.Skipf("cannot make a test clip: %v %s", err, out)
	}
	data, _ := os.ReadFile(clip)

	c, mock := newMockClient(t)
	d := &tg.Document{ID: 700, AccessHash: 7, FileReference: []byte{1}, MimeType: "video/mp4", Size: int64(len(data)), DCID: 2,
		Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeVideo{W: 160, H: 120, Duration: 3}, &tg.DocumentAttributeFilename{FileName: "clip.mp4"}}}
	mock.ExpectCall(&tg.MessagesGetMessagesRequest{ID: kerneltest.InIDs(9)}).ThenResult(&tg.MessagesMessages{Messages: []tg.MessageClass{
		&tg.Message{ID: 9, PeerID: &tg.PeerChat{ChatID: 2}, Date: 1_700_000_000, Media: &tg.MessageMediaDocument{Document: d}}}})
	part := &tg.UploadGetFileRequest{Location: &tg.InputDocumentFileLocation{ID: 700, AccessHash: 7, FileReference: []byte{1}}, Limit: downloadPartSize}
	part.SetPrecise(true)
	mock.ExpectCall(part).ThenResult(&tg.UploadFile{Type: &tg.StorageFileMp4{}, Bytes: data})

	rsp, err := c.ViewVideo(ViewVideoArguments{Chat: "cht[2]", MessageID: 9, MaxFrames: 3})
	if err != nil {
		t.Fatal(err)
	}
	if head := rsp.Content[0].TextContent.Text; !strings.Contains(head, "160x120") || !strings.Contains(head, "0:03 long") {
		t.Fatal(head)
	}
	images := 0
	for _, ct := range rsp.Content {
		if ct.ImageContent != nil {
			images++
		}
	}
	if images == 0 || images > 3 {
		t.Fatalf("%d frames", images)
	}
}
