package kernel

import (
	"database/sql"
	"fmt"
	"regexp"
	"strings"
)

// One SQLite database holds every account: its session is a row of
// `sessions` (name = account label), and every other table has an `account`
// column, because access hashes, limits and aliases belong to one account.

// DefaultAccount is the label of the account created before accounts had
// names, and of a single-account setup.
const DefaultAccount = "default"

var accountLabelRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

// ValidAccountLabel checks a label: 1-32 characters a-z, 0-9, _ or -.
func ValidAccountLabel(label string) error {
	if !accountLabelRe.MatchString(label) {
		return fmt.Errorf("account label %q: use 1-32 characters a-z, 0-9, _ or - (starting with a letter or digit)", label)
	}
	return nil
}

type accountTable struct {
	name   string
	create string // with the account column
	index  string // optional
}

var accountTables = []accountTable{
	{name: "peers", create: `CREATE TABLE IF NOT EXISTS peers (
		account     TEXT    NOT NULL DEFAULT 'default',
		kind        TEXT    NOT NULL,
		id          INTEGER NOT NULL,
		access_hash INTEGER NOT NULL DEFAULT 0,
		username    TEXT    NOT NULL DEFAULT '',
		updated_at  INTEGER NOT NULL DEFAULT (unixepoch()),
		title       TEXT    NOT NULL DEFAULT '',
		PRIMARY KEY (account, kind, id)
	)`},
	{name: "sent_messages", create: `CREATE TABLE IF NOT EXISTS sent_messages (
		id         INTEGER PRIMARY KEY AUTOINCREMENT,
		account    TEXT    NOT NULL DEFAULT 'default',
		peer       TEXT    NOT NULL,
		text_hash  TEXT    NOT NULL,
		message_id INTEGER NOT NULL DEFAULT 0,
		scheduled  INTEGER NOT NULL DEFAULT 0,
		sent_at    INTEGER NOT NULL
	)`, index: `CREATE INDEX IF NOT EXISTS sent_messages_account ON sent_messages (account, sent_at)`},
	{name: "audit_log", create: `CREATE TABLE IF NOT EXISTS audit_log (
		id        INTEGER PRIMARY KEY AUTOINCREMENT,
		account   TEXT    NOT NULL DEFAULT 'default',
		at        INTEGER NOT NULL,
		tool      TEXT    NOT NULL,
		tier      TEXT    NOT NULL,
		chat      TEXT    NOT NULL DEFAULT '',
		ok        INTEGER NOT NULL,
		error     TEXT    NOT NULL DEFAULT '',
		args_hash TEXT    NOT NULL
	)`, index: `CREATE INDEX IF NOT EXISTS audit_log_account ON audit_log (account, id)`},
	{name: "phone_lookups", create: `CREATE TABLE IF NOT EXISTS phone_lookups (
		account TEXT    NOT NULL DEFAULT 'default',
		at      INTEGER NOT NULL
	)`},
	{name: "contact_aliases", create: `CREATE TABLE IF NOT EXISTS contact_aliases (
		account  TEXT    NOT NULL DEFAULT 'default',
		alias    TEXT    NOT NULL,
		chat     TEXT    NOT NULL,
		title    TEXT    NOT NULL DEFAULT '',
		added_at INTEGER NOT NULL,
		PRIMARY KEY (account, alias)
	)`},
	{name: "bot_logins", create: `CREATE TABLE IF NOT EXISTS bot_logins (
		account  TEXT    NOT NULL DEFAULT 'default' PRIMARY KEY,
		bot_id   INTEGER NOT NULL,
		username TEXT    NOT NULL DEFAULT '',
		token    TEXT    NOT NULL,
		added_at INTEGER NOT NULL
	)`},
}

// needsAccountMigration reports whether a table from before accounts exists.
func needsAccountMigration(db *sql.DB) (bool, error) {
	for _, t := range accountTables {
		cols, err := tableColumns(db, t.name)
		if err != nil {
			return false, err
		}
		if len(cols) > 0 && !contains(cols, "account") {
			return true, nil
		}
	}
	return false, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// EnsureAccountTables creates the tables, and moves tables from before
// accounts into the new layout: their rows go to the default account.
func EnsureAccountTables(db *sql.DB) error {
	for _, t := range accountTables {
		if err := ensureAccountTable(db, t); err != nil {
			return fmt.Errorf("table %s: %w", t.name, err)
		}
	}
	return nil
}

func tableColumns(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, table string) ([]string, error) {
	rows, err := q.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, err
		}
		cols = append(cols, c)
	}
	return cols, rows.Err()
}

func ensureAccountTable(db *sql.DB, t accountTable) error {
	cols, err := tableColumns(db, t.name)
	if err != nil {
		return err
	}
	hasAccount := false
	for _, c := range cols {
		if c == "account" {
			hasAccount = true
		}
	}

	if len(cols) > 0 && !hasAccount {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		old := t.name + "_before_accounts"
		if _, err := tx.Exec(`ALTER TABLE ` + t.name + ` RENAME TO ` + old); err != nil {
			return err
		}
		if _, err := tx.Exec(t.create); err != nil {
			return err
		}
		newCols, err := tableColumns(tx, t.name)
		if err != nil {
			return err
		}
		keep := map[string]bool{}
		for _, c := range newCols {
			keep[c] = true
		}
		var copyCols []string
		for _, c := range cols {
			if keep[c] {
				copyCols = append(copyCols, c)
			}
		}
		list := strings.Join(copyCols, ", ")
		if _, err := tx.Exec(`INSERT INTO ` + t.name + ` (account, ` + list + `) SELECT 'default', ` + list + ` FROM ` + old); err != nil {
			return err
		}
		if _, err := tx.Exec(`DROP TABLE ` + old); err != nil {
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	} else if _, err := db.Exec(t.create); err != nil {
		return err
	}

	if t.index != "" {
		if _, err := db.Exec(t.index); err != nil {
			return err
		}
	}
	return nil
}

// DeleteAccountData removes an account's session and every row it owns.
func DeleteAccountData(db *sql.DB, account string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM sessions WHERE name = ?`, account); err != nil {
		return err
	}
	for _, t := range accountTables {
		if _, err := tx.Exec(`DELETE FROM `+t.name+` WHERE account = ?`, account); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RenameAccount moves a session and its rows to a new label.
func RenameAccount(db *sql.DB, from, to string) error {
	if err := ValidAccountLabel(to); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM sessions WHERE name = ?`, to).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("account %q already exists", to)
	}
	res, err := tx.Exec(`UPDATE sessions SET name = ? WHERE name = ?`, to, from)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("no account %q", from)
	}
	for _, t := range accountTables {
		if _, err := tx.Exec(`UPDATE `+t.name+` SET account = ? WHERE account = ?`, to, from); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AccountLabels lists the accounts that have a session, sorted.
func AccountLabels(db *sql.DB) ([]string, error) {
	rows, err := db.Query(`SELECT name FROM sessions ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out = append(out, name)
	}
	return out, rows.Err()
}
