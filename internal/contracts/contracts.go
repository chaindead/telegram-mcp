// Package contracts holds the messages modules exchange over the event bus.
// It is the only thing modules share besides the kernel: a module may import
// contracts, never another module.
package contracts

import "time"

// ToolInvoked is published after every call of a write or destructive tool.
// Args are the tool's arguments as the caller sent them; subscribers that
// store anything must not keep message text (the audit log stores a hash).
type ToolInvoked struct {
	Tool string
	Tier string
	Args any
	Err  error
	At   time.Time
}

// ResolveAlias asks for the chat behind a local contact alias (tg_set_contact_alias).
// Answered by the contacts module.
type ResolveAlias struct {
	Alias string
}

// AliasTarget is the answer to ResolveAlias.
type AliasTarget struct {
	Chat  string // usr[id:hash], cht[id] or chn[id:hash]
	Found bool
}
