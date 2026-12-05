// Reading what Telegram sends back after a change (Updates).

package kernel

import (
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
)

// ChatFromUpdates returns the first chat an Updates result carries.
func ChatFromUpdates(u tg.UpdatesClass) (ChatRef, bool) {
	var chats []tg.ChatClass
	switch v := u.(type) {
	case *tg.Updates:
		chats = v.Chats
	case *tg.UpdatesCombined:
		chats = v.Chats
	}
	e := NewEntities(nil, chats)
	for _, cc := range chats {
		switch v := cc.(type) {
		case *tg.Chat:
			return e.ChatRef(&tg.PeerChat{ChatID: v.ID})
		case *tg.Channel:
			return e.ChatRef(&tg.PeerChannel{ChannelID: v.ID})
		}
	}
	return ChatRef{}, false
}

// AddUpdatesPeers caches the users and chats of an Updates result.
func (c *Client) AddUpdatesPeers(u tg.UpdatesClass) {
	switch v := u.(type) {
	case *tg.Updates:
		c.Peers.Add(v.Users, v.Chats)
	case *tg.UpdatesCombined:
		c.Peers.Add(v.Users, v.Chats)
	}
}

func IsNotModified(err error) bool {
	return tgerr.Is(err, "CHAT_NOT_MODIFIED", "CHAT_ABOUT_NOT_MODIFIED", "CHAT_TITLE_NOT_MODIFIED", "PHOTO_NOT_MODIFIED")
}
