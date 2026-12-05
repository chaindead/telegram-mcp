package account

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the account module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_me", "Get current telegram account info", kernel.TierRead, c.GetMe),
		kernel.NewTool(c.Client, "tg_list_accounts", "The accounts this server runs, with their labels", kernel.TierRead, c.ListAccounts),
		kernel.NewTool(c.Client, "tg_get_full_user", "A user's profile: bio, birthday, last seen, personal channel, common chats count, extra usernames and flags (contact, premium, verified, scam...)."+kernel.UntrustedNote, kernel.TierRead, c.GetFullUser),
		kernel.NewTool(c.Client, "tg_get_user_status", "When a user was last online, as far as their privacy settings show.", kernel.TierRead, c.GetUserStatus),
		kernel.NewTool(c.Client, "tg_get_user_photos", "A user's profile photos: ids and dates.", kernel.TierRead, c.GetUserPhotos),
		kernel.NewTool(c.Client, "tg_get_bot_info", "A bot's description, about text and commands."+kernel.UntrustedNote, kernel.TierRead, c.GetBotInfo),
		kernel.NewTool(c.Client, "tg_get_privacy_settings", "Your privacy settings (last seen, phone, photo, bio, birthday, forwards, calls, voice messages, group invites): who may see what, with exceptions. Changes nothing.", kernel.TierRead, c.GetPrivacySettings),
	)

	// Destructive: hidden unless TG_EXPOSED_TOOLS exposes them, and every call needs confirm=true.
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_update_profile", "Change your first name, last name or bio. Everyone sees it", kernel.TierDestructive, c.UpdateProfile),
		kernel.NewTool(c.Client, "tg_set_profile_photo", "Set your profile photo from a jpg/png in the upload folder. Everyone sees it", kernel.TierDestructive, c.SetProfilePhoto),
		kernel.NewTool(c.Client, "tg_delete_profile_photo", "Delete your current profile photo, or the given photo ids from tg_get_user_photos", kernel.TierDestructive, c.DeleteProfilePhoto),
		kernel.NewTool(c.Client, "tg_set_privacy_settings", "Change one privacy setting (who sees last seen, phone, photo...). Keeps existing exceptions unless replace_exceptions", kernel.TierDestructive, c.SetPrivacySettings),
	)
	return tools
}
