package realtime

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
)

// Tools are the tools of the realtime module.
//
// nolint:lll
func (c *Module) Tools() []kernel.Tool {
	var tools []kernel.Tool
	tools = append(tools,
		kernel.NewTool(c.Client, "tg_get_messages_after", "Messages of a chat newer than after_id, oldest first, to catch up after tg_wait_for_events or a gap."+kernel.UntrustedNote, kernel.TierRead, c.GetMessagesAfter),
	)

	if c.events != nil {
		tools = append(tools, kernel.NewTool(c.Client, "tg_wait_for_events",
			"Wait (up to 50 s) for new messages in private chats and groups, as events with ids and senders but no text. Pass after_seq and boot from the previous result; on gap or reset, catch up with tg_get_messages_after. Read-only",
			kernel.TierRead, c.WaitForEvents),
			kernel.NewTool(c.Client, "tg_wait_for_new_message", "Wait (up to 50 s) until someone writes to you in a private chat; lists chats with pending messages without taking them. Read-only", kernel.TierRead, c.WaitForNewMessage),
			kernel.NewTool(c.Client, "tg_wait_for_settled_message", "Wait until a private chat's burst of incoming messages has gone quiet (settle_ms), then take it: chat, sender, count and message id range, no text. Read-only", kernel.TierRead, c.WaitForSettledMessage),
			kernel.NewTool(c.Client, "tg_enable_incoming_feed", "Write each settled burst of incoming private messages as a JSON line to the local feed file (mode 0600), for a watcher such as tail -F. Takes bursts before tg_wait_for_settled_message does", kernel.TierWrite, c.EnableIncomingFeed),
			kernel.NewTool(c.Client, "tg_disable_incoming_feed", "Stop the incoming feed", kernel.TierWrite, c.DisableIncomingFeed),
			kernel.NewTool(c.Client, "tg_incoming_feed_status", "Whether the incoming feed runs, its file, and how to watch it. Read-only", kernel.TierRead, c.IncomingFeedStatus))
	}
	return tools
}
