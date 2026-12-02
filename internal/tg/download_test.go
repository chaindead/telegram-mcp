package tg

import (
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestSanitizeFileName(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"plain", "report.pdf", "report.pdf"},
		{"unicode kept", "отчёт 2026.pdf", "отчёт 2026.pdf"},
		{"unix path", "../../etc/passwd", "passwd"},
		{"windows path", `C:\Users\x\evil.exe`, "evil.exe"},
		{"leading dots", "...hidden", "hidden"},
		{"dot dot only", "..", ""},
		{"trailing slash", "dir/", ""},
		{"empty", "", ""},
		{"spaces only", "   ", ""},
		{"control and reserved", "a\x00b\nc:d?.txt", "a_b_c_d_.txt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sanitizeFileName(tt.in)
			if got != tt.want {
				t.Errorf("sanitizeFileName(%q) = %q, want %q", tt.in, got, tt.want)
			}
			if strings.ContainsAny(got, `/\`) {
				t.Errorf("sanitizeFileName(%q) = %q contains a path separator", tt.in, got)
			}
		})
	}
}

func TestSanitizeFileNameLong(t *testing.T) {
	got := sanitizeFileName(strings.Repeat("я", 300) + ".pdf")
	if len(got) > 200 {
		t.Fatalf("len = %d, want <= 200", len(got))
	}
	if !strings.HasSuffix(got, ".pdf") {
		t.Errorf("got %q, want .pdf suffix kept", got)
	}
	if !strings.HasPrefix(got, "я") || strings.ContainsRune(got, '\uFFFD') {
		t.Errorf("got %q, want valid UTF-8 prefix", got)
	}
}

func TestDocumentFileName(t *testing.T) {
	tests := []struct {
		name     string
		msgID    int
		fileName string
		mime     string
		want     string
	}{
		{"original name", 42, "photo.png", "image/png", "42_photo.png"},
		{"path stripped", 42, "a/b/c.txt", "text/plain", "42_c.txt"},
		{"fallback known mime", 7, "", "application/pdf", "7.pdf"},
		{"fallback dot name", 7, "..", "image/jpeg", "7.jpg"},
		{"fallback unknown mime", 7, "", "application/x-unknown", "7.bin"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := documentFileName(tt.msgID, tt.fileName, tt.mime); got != tt.want {
				t.Errorf("documentFileName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSanitizeDirName(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"chn[123:456]", "chn_123_456"},
		{"cht[789]", "cht_789"},
		{"some_user", "some_user"},
		{"../..", "dialog"},
		{"", "dialog"},
	}

	for _, tt := range tests {
		if got := sanitizeDirName(tt.in); got != tt.want {
			t.Errorf("sanitizeDirName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLargestPhotoSize(t *testing.T) {
	tests := []struct {
		name   string
		sizes  []tg.PhotoSizeClass
		want   string
		wantOK bool
	}{
		{"empty", nil, "", false},
		{
			"only inline sizes",
			[]tg.PhotoSizeClass{
				&tg.PhotoStrippedSize{Type: "i"},
				&tg.PhotoCachedSize{Type: "s", W: 90, H: 90},
				&tg.PhotoSizeEmpty{Type: "x"},
			},
			"", false,
		},
		{
			"largest area wins",
			[]tg.PhotoSizeClass{
				&tg.PhotoStrippedSize{Type: "i"},
				&tg.PhotoSize{Type: "m", W: 320, H: 240, Size: 20000},
				&tg.PhotoSize{Type: "y", W: 1280, H: 960, Size: 150000},
				&tg.PhotoSize{Type: "x", W: 800, H: 600, Size: 80000},
			},
			"y", true,
		},
		{
			"progressive counted",
			[]tg.PhotoSizeClass{
				&tg.PhotoSize{Type: "x", W: 800, H: 600, Size: 80000},
				&tg.PhotoSizeProgressive{Type: "w", W: 2560, H: 1920, Sizes: []int{1000, 50000, 400000}},
			},
			"w", true,
		},
		{
			"same area larger bytes",
			[]tg.PhotoSizeClass{
				&tg.PhotoSize{Type: "a", W: 100, H: 100, Size: 10},
				&tg.PhotoSize{Type: "b", W: 100, H: 100, Size: 20},
			},
			"b", true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := largestPhotoSize(tt.sizes)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("largestPhotoSize() = (%q, %v), want (%q, %v)", got, ok, tt.want, tt.wantOK)
			}
		})
	}
}

func TestDescribeMedia(t *testing.T) {
	tests := []struct {
		name  string
		media tg.MessageMediaClass
		want  string
	}{
		{"none", nil, ""},
		{"empty", &tg.MessageMediaEmpty{}, ""},
		{"photo", &tg.MessageMediaPhoto{Photo: &tg.Photo{}}, "photo"},
		{
			"document with name",
			&tg.MessageMediaDocument{Document: &tg.Document{
				MimeType:   "application/pdf",
				Attributes: []tg.DocumentAttributeClass{&tg.DocumentAttributeFilename{FileName: "a.pdf"}},
			}},
			"document:application/pdf a.pdf",
		},
		{
			"document without name",
			&tg.MessageMediaDocument{Document: &tg.Document{MimeType: "video/mp4"}},
			"document:video/mp4",
		},
		{"document empty", &tg.MessageMediaDocument{Document: &tg.DocumentEmpty{}}, "document"},
		{"geo", &tg.MessageMediaGeo{}, "geo"},
		{"web page", &tg.MessageMediaWebPage{}, "webpage"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := describeMedia(tt.media); got != tt.want {
				t.Errorf("describeMedia() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestMediaLocationSkips(t *testing.T) {
	tests := []struct {
		name  string
		media tg.MessageMediaClass
	}{
		{"no media", nil},
		{"photo empty", &tg.MessageMediaPhoto{Photo: &tg.PhotoEmpty{}}},
		{"geo", &tg.MessageMediaGeo{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loc, _, skip := mediaLocation(&tg.Message{ID: 1, Media: tt.media})
			if loc != nil || skip == "" {
				t.Errorf("mediaLocation() = (%v, %q), want skip reason", loc, skip)
			}
		})
	}
}

func TestIsInside(t *testing.T) {
	tests := []struct {
		dir, path string
		want      bool
	}{
		{"/a/b", "/a/b/c.txt", true},
		{"/a/b", "/a/b/..c", true},
		{"/a/b", "/a/c.txt", false},
		{"/a/b", "/a/b/../c", false},
		{"/a/b", "/a/bc/d", false},
	}

	for _, tt := range tests {
		if got := isInside(tt.dir, tt.path); got != tt.want {
			t.Errorf("isInside(%q, %q) = %v, want %v", tt.dir, tt.path, got, tt.want)
		}
	}
}
