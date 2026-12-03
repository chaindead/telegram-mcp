package tg

import (
	"context"
	"fmt"
	"reflect"
	"sort"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

// generalTopic is the id of a forum's General topic.
const generalTopic = 1

// callScope is what a tool call says about where it writes.
type callScope struct {
	// chat is the chat the topic and message ids belong to.
	chat string
	// other chats the call writes to with no topic of their own
	// (forward destination, a list of chats).
	others []string
	topic  int
	msgIDs []int
}

// Argument names that hold the chat a tool writes to, and the ids that tie
// the call to a topic.
var (
	scopeChatFields  = map[string]bool{"chat": true, "name": true}
	scopeOtherFields = map[string]bool{"to": true, "channel": true, "chats": true}
	scopeTopicFields = map[string]bool{"topic_id": true, "topic": true}
	scopeMsgFields   = map[string]bool{"message_id": true, "message_ids": true, "reply_to": true, "target_message_id": true}
)

// scopeOf reads the chat, topic and message ids from tool arguments by
// their JSON names. "name" counts as a chat only when its description says
// it is a dialog.
func scopeOf(args any) callScope {
	var s callScope
	v := reflect.ValueOf(args)
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return s
	}
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name := strings.Split(f.Tag.Get("json"), ",")[0]
		fv := v.Field(i)
		switch {
		case scopeChatFields[name] && fv.Kind() == reflect.String:
			if name == "name" && !strings.Contains(strings.ToLower(f.Tag.Get("jsonschema")), "dialog") {
				continue
			}
			s.chat = fv.String()
		case scopeOtherFields[name] && fv.Kind() == reflect.String:
			if fv.String() != "" {
				s.others = append(s.others, fv.String())
			}
		case scopeOtherFields[name] && fv.Kind() == reflect.Slice && fv.Type().Elem().Kind() == reflect.String:
			for j := 0; j < fv.Len(); j++ {
				s.others = append(s.others, fv.Index(j).String())
			}
		case scopeTopicFields[name] && fv.Kind() == reflect.Int:
			s.topic = int(fv.Int())
		case scopeMsgFields[name] && fv.Kind() == reflect.Int:
			if fv.Int() > 0 {
				s.msgIDs = append(s.msgIDs, int(fv.Int()))
			}
		case scopeMsgFields[name] && fv.Kind() == reflect.Slice && fv.Type().Elem().Kind() == reflect.Int:
			for j := 0; j < fv.Len(); j++ {
				if id := int(fv.Index(j).Int()); id > 0 {
					s.msgIDs = append(s.msgIDs, id)
				}
			}
		}
	}
	return s
}

// checkTopicScope refuses a write or destructive call to a forum that
// TG_ALLOWED_CHATS limits to some topics, unless the call names only those
// topics: by topic_id, or by messages (reply_to, message ids) that are in
// them. Calls that name no topic, such as chat-wide settings, are refused.
func (c *Client) checkTopicScope(args any) error {
	if !c.access.hasTopics() {
		return nil
	}
	if _, ok := args.(onlyReadsChats); ok {
		return nil
	}
	s := scopeOf(args)
	if s.chat == "" && len(s.others) == 0 {
		return nil
	}
	return c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		if err := c.loadAccess(ctx, api); err != nil {
			return err
		}
		limited := func(name string) (tg.InputPeerClass, map[int]bool, error) {
			p, err := c.resolvePeerRaw(ctx, api, name)
			if err != nil {
				return nil, nil, err
			}
			return p, c.access.topicKeys[inputPeerKey(p)], nil
		}

		for _, name := range s.others {
			_, topics, err := limited(name)
			if err != nil {
				return err
			}
			if topics != nil {
				return fmt.Errorf("refused: %s is limited to topics %s in TG_ALLOWED_CHATS and this tool cannot target a topic", name, topicList(topics))
			}
		}
		if s.chat == "" {
			return nil
		}

		peer, topics, err := limited(s.chat)
		if err != nil || topics == nil {
			return err // the tool reports resolve errors itself
		}
		if s.topic == 0 && len(s.msgIDs) == 0 {
			return fmt.Errorf("refused: this chat is limited to topics %s in TG_ALLOWED_CHATS; name the topic (topic_id or reply_to a message in it)", topicList(topics))
		}
		if s.topic != 0 && !topics[s.topic] {
			return fmt.Errorf("refused: topic %d is not allowed in TG_ALLOWED_CHATS (allowed: %s)", s.topic, topicList(topics))
		}
		if len(s.msgIDs) == 0 {
			return nil
		}
		found, err := messageTopics(ctx, api, peer, s.msgIDs)
		if err != nil {
			return err
		}
		for _, id := range s.msgIDs {
			topic, ok := found[id]
			if !ok {
				return fmt.Errorf("refused: message %d not found, so its topic cannot be checked", id)
			}
			if !topics[topic] {
				return fmt.Errorf("refused: message %d is in topic %d, which is not allowed in TG_ALLOWED_CHATS (allowed: %s)", id, topic, topicList(topics))
			}
		}
		return nil
	})
}

// messageTopics returns the forum topic of each message found.
func messageTopics(ctx context.Context, api *tg.Client, peer tg.InputPeerClass, ids []int) (map[int]int, error) {
	ch, ok := peer.(*tg.InputPeerChannel)
	if !ok {
		return nil, fmt.Errorf("refused: topics are limited for a chat that is not a forum")
	}
	in := make([]tg.InputMessageClass, 0, len(ids))
	for _, id := range ids {
		in = append(in, &tg.InputMessageID{ID: id})
	}
	res, err := api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
		Channel: &tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash},
		ID:      in,
	})
	if err != nil {
		return nil, fmt.Errorf("check message topics: %w", err)
	}
	mod, ok := res.AsModified()
	if !ok {
		return nil, fmt.Errorf("check message topics: unexpected %T", res)
	}
	out := map[int]int{}
	for _, m := range mod.GetMessages() {
		switch msg := m.(type) {
		case *tg.Message:
			out[msg.ID] = topicOfReply(msg.ID, msg.ReplyTo, false)
		case *tg.MessageService:
			_, created := msg.Action.(*tg.MessageActionTopicCreate)
			out[msg.ID] = topicOfReply(msg.ID, msg.ReplyTo, created)
		}
	}
	return out, nil
}

// topicOfReply works out the forum topic of a message from its reply header.
// The message that created a topic has the topic's id.
func topicOfReply(id int, reply tg.MessageReplyHeaderClass, createsTopic bool) int {
	if createsTopic {
		return id
	}
	h, ok := reply.(*tg.MessageReplyHeader)
	if !ok || !h.ForumTopic {
		return generalTopic
	}
	if h.ReplyToTopID != 0 {
		return h.ReplyToTopID
	}
	return h.ReplyToMsgID
}

func topicList(topics map[int]bool) string {
	ids := make([]int, 0, len(topics))
	for id := range topics {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprint(id)
	}
	return strings.Join(parts, ", ")
}

// onlyReadsChats marks arguments of tools that are write tier for another
// reason (they write a local file) but only read the chats they name, so
// the topic limit does not apply to them.
type onlyReadsChats interface{ onlyReadsChats() }

func (ExportArguments) onlyReadsChats()       {}
func (ExportUnreadArguments) onlyReadsChats() {}
