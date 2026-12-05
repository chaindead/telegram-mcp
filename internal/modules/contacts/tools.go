package contacts

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the contacts module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_list_contacts", "Your contacts (address book) with phone and mutual flag, optionally filtered by name, username or phone, paged."+kernel.UntrustedNote, kernel.TierRead, c.ListContacts),
		kernel.NewTool(c.Client, "tg_search_contacts", "Find contacts in your address book by part of a name, username or phone. Does not search Telegram globally (use tg_search_chats)."+kernel.UntrustedNote, kernel.TierRead, c.SearchContacts),
		kernel.NewTool(c.Client, "tg_get_contact_ids", "User ids of all your contacts.", kernel.TierRead, c.GetContactIDs),
		kernel.NewTool(c.Client, "tg_get_direct_chat_by_contact", "Find contacts by name and their private chats: whether one exists, unread count, last message date."+kernel.UntrustedNote, kernel.TierRead, c.GetDirectChatByContact),
		kernel.NewTool(c.Client, "tg_get_contact_chats", "The private chat with a user and the groups and channels you share with them."+kernel.UntrustedNote, kernel.TierRead, c.GetContactChats),
		kernel.NewTool(c.Client, "tg_get_last_interaction", "Latest messages of the private chat with a user and when you last talked."+kernel.UntrustedNote, kernel.TierRead, c.GetLastInteraction),
		kernel.NewTool(c.Client, "tg_resolve_phone", "Find the Telegram user behind a phone number. Numbers in your contacts are answered locally; other lookups are capped per day (TG_PHONE_LOOKUPS_PER_DAY, default 10)."+kernel.UntrustedNote, kernel.TierRead, c.ResolvePhone),
		kernel.NewTool(c.Client, "tg_get_blocked_users", "Users and chats you blocked, with when."+kernel.UntrustedNote, kernel.TierRead, c.GetBlockedUsers),
		kernel.NewTool(c.Client, "tg_add_contact", "Add a user to your contacts by name or by phone number (phone counts toward the daily phone lookup cap). share_phone lets them see your number", kernel.TierWrite, c.AddContact),
		kernel.NewTool(c.Client, "tg_list_contact_aliases", "Your local nicknames for users (set with tg_set_contact_alias). Every tool accepts an alias where it takes a chat name. Read-only", kernel.TierRead, c.ListContactAliases),
		kernel.NewTool(c.Client, "tg_set_contact_alias", "Give a user a local nickname (e.g. mom, boss) usable instead of their name in every tool. Stored only on this machine; @name always means a username", kernel.TierWrite, c.SetContactAlias),
		kernel.NewTool(c.Client, "tg_delete_contact_alias", "Delete a local contact nickname. Nothing changes on Telegram", kernel.TierWrite, c.DeleteContactAlias),
		kernel.NewTool(c.Client, "tg_export_contacts", "Write your contacts (with phone numbers) to a json or csv file in the export folder; returns the file path", kernel.TierWrite, c.ExportContacts),
	)

	// Destructive: hidden unless TG_EXPOSED_TOOLS exposes them, and every call needs confirm=true.
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_delete_contact", "Remove up to 10 users from your address book (chats stay)", kernel.TierDestructive, c.DeleteContact),
		kernel.NewTool(c.Client, "tg_block_user", "Block a user or bot: they can no longer message or call you", kernel.TierDestructive, c.BlockUser),
		kernel.NewTool(c.Client, "tg_unblock_user", "Unblock a user or bot", kernel.TierDestructive, c.UnblockUser),
		kernel.NewTool(c.Client, "tg_import_contacts", "Add up to 10 people to your contacts by phone number; every number counts toward the daily phone lookup cap", kernel.TierDestructive, c.ImportContacts),
	)
	return tools
}
