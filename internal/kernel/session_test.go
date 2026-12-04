package kernel

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/gotd/td/session"
)

func TestSQLiteSession(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "s.db")

	s, err := OpenSQLiteSession(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.LoadSession(ctx); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
	for _, v := range []string{"one", "two"} {
		if err := s.StoreSession(ctx, []byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Close()

	s, err = OpenSQLiteSession(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadSession(ctx)
	if err != nil || string(got) != "two" {
		t.Fatalf("got %q, %v", got, err)
	}
}
