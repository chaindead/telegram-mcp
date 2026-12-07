package kernel

import (
	"testing"
	"time"
)

// Big uploads get time in proportion to their size, not the 60 s call timeout.
func TestUploadTimeout(t *testing.T) {
	if got := UploadTimeout(0); got != CallTimeout {
		t.Fatalf("empty: %v", got)
	}
	lesson := int64(225 << 20)
	if got := UploadTimeout(lesson); got < CallTimeout+225*time.Second {
		t.Fatalf("225 MB gets %v", got)
	}
	if got := UploadTimeout(int64(2400) << 20); got < 40*time.Minute {
		t.Fatalf("2.4 GB gets %v", got)
	}
}
