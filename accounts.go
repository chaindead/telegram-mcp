package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/urfave/cli/v3"
)

func openAccountsDB(cmd *cli.Command) (*sql.DB, error) {
	path := cmd.Root().String("session")
	if !kernel.IsSQLitePath(path) {
		return nil, fmt.Errorf("accounts live in a SQLite session database: set TG_SESSION_PATH to a .db file (now %s)", path)
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("session database not found (%s): log in first with auth", path)
	}
	return kernel.OpenSQLiteDB(path)
}

func accountsList(_ context.Context, cmd *cli.Command) error {
	db, err := openAccountsDB(cmd)
	if err != nil {
		return err
	}
	defer db.Close()
	labels, err := kernel.AccountLabels(db)
	if err != nil {
		return err
	}
	if len(labels) == 0 {
		fmt.Println("No accounts yet. Log in with: telegram-mcp auth --account <label> --qr (or --bot for a bot)")
	}
	bots, err := kernel.BotLogins(db)
	if err != nil {
		return err
	}
	for _, l := range labels {
		if name, ok := bots[l]; ok {
			fmt.Printf("%s (bot @%s)\n", l, name)
			continue
		}
		fmt.Println(l)
	}
	return nil
}

func accountsRename(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 2 {
		return errors.New("usage: telegram-mcp accounts rename <old> <new>")
	}
	db, err := openAccountsDB(cmd)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := kernel.RenameAccount(db, cmd.Args().Get(0), cmd.Args().Get(1)); err != nil {
		return err
	}
	fmt.Printf("Renamed %s to %s\n", cmd.Args().Get(0), cmd.Args().Get(1))
	return nil
}

func accountsRemove(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return errors.New("usage: telegram-mcp accounts remove <label> --yes")
	}
	label := cmd.Args().Get(0)
	if !cmd.Bool("yes") {
		return fmt.Errorf("this deletes the session and stored data of %s (the Telegram account itself stays); add --yes to confirm", label)
	}
	db, err := openAccountsDB(cmd)
	if err != nil {
		return err
	}
	defer db.Close()
	labels, err := kernel.AccountLabels(db)
	if err != nil {
		return err
	}
	found := false
	for _, l := range labels {
		found = found || l == label
	}
	if !found {
		return fmt.Errorf("no account %q", label)
	}
	if err := kernel.DeleteAccountData(db, label); err != nil {
		return err
	}
	fmt.Printf("Removed %s from this database. The login still shows in Telegram under Settings > Devices until you end it there.\n", label)
	return nil
}
