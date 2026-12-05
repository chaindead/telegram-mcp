package messaging

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
)

func TestExportPathStaysInFolder(t *testing.T) {
	dir := t.TempDir()
	if p, err := kernel.ExportPath(dir, "chat.md"); err != nil || p != filepath.Join(dir, "chat.md") {
		t.Fatalf("%q %v", p, err)
	}
	for _, bad := range []string{"../x.md", "/etc/passwd", "a/b.md", ".hidden", ".."} {
		if _, err := kernel.ExportPath(dir, bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
	if name := exportFileName("usr[5:-9]", time.Unix(0, 0), time.Unix(3600, 0), "md"); strings.ContainsAny(name, "[]:/") {
		t.Fatalf("unsafe name %q", name)
	}
}

func TestWriteExportFormats(t *testing.T) {
	dir := t.TempDir()
	msgs := []kernel.Message{
		{ID: 1, Date: "2026-11-30 10:00:00", FromTitle: "Ann", Text: "first, with \"quotes\""},
		{ID: 2, Date: "2026-12-01 09:15:00", From: "bob", Text: "second", ReplyTo: 1, Media: "photo"},
	}
	from, to := time.Date(2026, 11, 30, 0, 0, 0, 0, time.Local), time.Date(2026, 12, 1, 23, 59, 0, 0, time.Local)

	for _, format := range []string{"md", "jsonl", "csv"} {
		path := filepath.Join(dir, "x."+format)
		if err := writeExport(path, format, "chat", from, to, msgs); err != nil {
			t.Fatal(format, err)
		}
		data, _ := os.ReadFile(path)
		s := string(data)
		if !strings.Contains(s, "second") {
			t.Fatalf("%s missing text:\n%s", format, s)
		}
		switch format {
		case "md":
			if !strings.Contains(s, "## 2026-11-30") || !strings.Contains(s, "reply to #1") || !strings.Contains(s, "[photo]") {
				t.Fatalf("md:\n%s", s)
			}
		case "jsonl":
			if strings.Count(s, "\n") != 2 {
				t.Fatalf("jsonl lines:\n%s", s)
			}
		case "csv":
			if !strings.HasPrefix(s, "id,date,") || !strings.Contains(s, `"first, with ""quotes"""`) {
				t.Fatalf("csv:\n%s", s)
			}
		}
	}
}
