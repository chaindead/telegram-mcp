package chats

import (
	"context"
	"fmt"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/pkg/errors"
)

// nolint:lll
type RecommendedArguments struct {
	Channel string `json:"channel,omitempty" jsonschema:"description=Channel name (username or chn[id:hash]) to get similar channels for. Empty: channels Telegram recommends for this account"`
}

type RecommendedChannel struct {
	Name         string `json:"name"`
	Title        string `json:"title"`
	Participants int    `json:"participants,omitempty"`
	Joined       bool   `json:"joined,omitempty"`
	Verified     bool   `json:"verified,omitempty"`
}

type RecommendedResponse struct {
	For      string               `json:"for,omitempty"`
	Channels []RecommendedChannel `json:"channels"`
	// Total is the full number of recommendations when Telegram returns
	// only part of them (more are shown to Premium accounts).
	Total int `json:"total,omitempty"`
}

// GetRecommendedChannels returns channels similar to a channel, or general recommendations.
func (c *Module) GetRecommendedChannels(args RecommendedArguments) (*mcp.ToolResponse, error) {
	rsp := RecommendedResponse{For: args.Channel, Channels: []RecommendedChannel{}}

	if err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		req := &tg.ChannelsGetChannelRecommendationsRequest{}
		if args.Channel != "" {
			p, err := c.ResolvePeer(ctx, api, args.Channel)
			if err != nil {
				return err
			}
			ch, ok := p.(*tg.InputPeerChannel)
			if !ok {
				return fmt.Errorf("%q is not a channel", args.Channel)
			}
			req.SetChannel(&tg.InputChannel{ChannelID: ch.ChannelID, AccessHash: ch.AccessHash})
		}

		res, err := api.ChannelsGetChannelRecommendations(ctx, req)
		if err != nil {
			return fmt.Errorf("get recommendations: %w", err)
		}

		var chats []tg.ChatClass
		switch v := res.(type) {
		case *tg.MessagesChats:
			chats = v.Chats
		case *tg.MessagesChatsSlice:
			chats, rsp.Total = v.Chats, v.Count
		}
		c.Peers.Add(nil, chats)

		visible, err := c.VisibleFunc(ctx, api)
		if err != nil {
			return err
		}

		for _, cc := range chats {
			ch, ok := cc.(*tg.Channel)
			if !ok || !visible(kernel.PeerKindChannel, ch.ID) {
				continue
			}
			count, _ := ch.GetParticipantsCount()
			rsp.Channels = append(rsp.Channels, RecommendedChannel{
				Name:         kernel.GetUsername(ch),
				Title:        ch.Title,
				Participants: count,
				Joined:       !ch.Left,
				Verified:     ch.Verified,
			})
		}

		if rsp.Total <= len(rsp.Channels) {
			rsp.Total = 0
		}
		return nil
	}); err != nil {
		return nil, errors.Wrap(err, "failed to get recommended channels")
	}

	return kernel.JSONResponse(rsp)
}
