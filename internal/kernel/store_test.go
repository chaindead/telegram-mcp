package kernel

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/gotd/td/session"
	"github.com/gotd/td/tg"
)

// An old database (one account, tables without the account column) keeps
// its data under the default account.
func TestMigrateOldDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.db")
	old, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`CREATE TABLE sessions (name TEXT PRIMARY KEY, data BLOB NOT NULL, updated_at INTEGER NOT NULL DEFAULT (unixepoch()))`,
		`INSERT INTO sessions (name, data) VALUES ('default', x'01')`,
		`CREATE TABLE peers (kind TEXT NOT NULL, id INTEGER NOT NULL, access_hash INTEGER NOT NULL DEFAULT 0, username TEXT NOT NULL DEFAULT '', updated_at INTEGER NOT NULL DEFAULT (unixepoch()), PRIMARY KEY (kind, id))`,
		`INSERT INTO peers (kind, id, access_hash, username) VALUES ('user', 5, 55, 'ann')`,
		`CREATE TABLE contact_aliases (alias TEXT PRIMARY KEY, chat TEXT NOT NULL, title TEXT NOT NULL DEFAULT '', added_at INTEGER NOT NULL)`,
		`INSERT INTO contact_aliases VALUES ('boss', 'usr[5:55]', 'Ann', 1)`,
		`CREATE TABLE phone_lookups (at INTEGER NOT NULL)`,
		`INSERT INTO phone_lookups VALUES (1)`,
	} {
		if _, err := old.Exec(q); err != nil {
			t.Fatal(q, err)
		}
	}
	_ = old.Close()

	db, err := OpenSQLiteDB(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := os.Stat(path + ".before-accounts"); err != nil {
		t.Fatalf("backup before migration: %v", err)
	}
	// Opening twice must not migrate again.
	if err := EnsureAccountTables(db); err != nil {
		t.Fatal(err)
	}

	peers, err := NewPeerCache(db, DefaultAccount)
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := peers.ByUsername("ann"); !ok || p.AccessHash != 55 {
		t.Fatalf("peer not migrated: %+v %v", p, ok)
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM contact_aliases WHERE account = 'default' AND alias = 'boss'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("alias not migrated: %d %v", n, err)
	}
	if err := db.QueryRow(`SELECT COUNT(*) FROM phone_lookups WHERE account = 'default'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("phone lookups: %d %v", n, err)
	}
	if labels, _ := AccountLabels(db); len(labels) != 1 || labels[0] != DefaultAccount {
		t.Fatalf("labels: %v", labels)
	}
}

// Two accounts in one database never see each other's session or peers.
func TestAccountsAreSeparate(t *testing.T) {
	db, err := OpenSQLiteDB(filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()

	main, biz := NewAccountSession(db, "main"), NewAccountSession(db, "business")
	if err := main.StoreSession(ctx, []byte("A")); err != nil {
		t.Fatal(err)
	}
	if _, err := biz.LoadSession(ctx); err != session.ErrNotFound {
		t.Fatalf("business must have no session yet: %v", err)
	}
	if err := biz.StoreSession(ctx, []byte("B")); err != nil {
		t.Fatal(err)
	}
	if data, _ := main.LoadSession(ctx); string(data) != "A" {
		t.Fatalf("main session overwritten: %q", data)
	}

	// The same user has a different access hash for each account.
	pm, _ := NewPeerCache(db, "main")
	pb, _ := NewPeerCache(db, "business")
	pm.Add([]tg.UserClass{&tg.User{ID: 5, AccessHash: 1, Username: "ann"}}, nil)
	pb.Add([]tg.UserClass{&tg.User{ID: 5, AccessHash: 2, Username: "ann"}}, nil)
	pm2, _ := NewPeerCache(db, "main")
	if p, _ := pm2.ByUsername("ann"); p.AccessHash != 1 {
		t.Fatalf("main must keep its own access hash: %+v", p)
	}

	if err := RenameAccount(db, "main", "business"); err == nil {
		t.Fatal("rename onto an existing account must fail")
	}
	if err := RenameAccount(db, "main", "personal"); err != nil {
		t.Fatal(err)
	}
	pp, _ := NewPeerCache(db, "personal")
	if p, _ := pp.ByUsername("ann"); p.AccessHash != 1 {
		t.Fatalf("rename must move peers: %+v", p)
	}

	if err := DeleteAccountData(db, "business"); err != nil {
		t.Fatal(err)
	}
	labels, _ := AccountLabels(db)
	if len(labels) != 1 || labels[0] != "personal" {
		t.Fatalf("labels after delete: %v", labels)
	}
	pb2, _ := NewPeerCache(db, "business")
	if _, ok := pb2.ByUsername("ann"); ok {
		t.Fatal("deleted account must leave no peers")
	}
}

func TestValidAccountLabel(t *testing.T) {
	for _, ok := range []string{"default", "business", "shop-2", "a_b"} {
		if ValidAccountLabel(ok) != nil {
			t.Errorf("%q must be valid", ok)
		}
	}
	for _, bad := range []string{"", "Business", "-x", "a b", "x;drop"} {
		if ValidAccountLabel(bad) == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}
