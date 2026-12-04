// Package contacts is the contacts module: your address book, blocked users,
// phone lookups and local contact aliases.
//
// It answers contracts.ResolveAlias on the event bus, so every tool that
// takes a chat name accepts an alias.
package contacts

import (
	"context"
	"fmt"

	"github.com/chaindead/telegram-mcp/internal/contracts"
	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
)

// Module is the contacts module of one account.
type Module struct {
	*kernel.Client

	aliases  *AliasStore
	phones   *phoneCap
	contacts contactsCache
}

// New opens the account's aliases and phone lookup log and answers alias
// queries on the account's bus.
func New(c *kernel.Client) (*Module, error) {
	phones, err := newPhoneCap(c.DB(), c.AccountLabel, DefaultPhoneLookupsPerDay)
	if err != nil {
		return nil, fmt.Errorf("phone lookup log: %w", err)
	}
	aliases, err := newAliasStore(c.DB(), c.AccountLabel)
	if err != nil {
		return nil, fmt.Errorf("contact aliases: %w", err)
	}
	m := &Module{Client: c, aliases: aliases, phones: phones}
	eventbus.Handle(c.Bus, func(_ context.Context, q contracts.ResolveAlias) (contracts.AliasTarget, error) {
		a, ok := m.aliasesStore().Lookup(q.Alias)
		return contracts.AliasTarget{Chat: a.Chat, Found: ok}, nil
	})
	return m, nil
}

// Aliases is the account's alias store.
func (c *Module) Aliases() *AliasStore { return c.aliasesStore() }
