package messaging

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/pkg/errors"
)

type ReadArguments struct {
	Name  string `json:"name" jsonschema:"description=Name of the dialog"`
	MaxID int    `json:"max_id,omitempty" jsonschema:"description=Mark read only up to this message id (default: everything)"`
}

type ReadResponse struct {
	Result string `json:"result"`
}

func (c *Module) ReadHistory(args ReadArguments) (*mcp.ToolResponse, error) {
	var affectedMsgs *tg.MessagesAffectedMessages
	if err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		inputPeer, err := c.ResolveTarget(ctx, api, args.Name, kernel.TierWrite)
		if err != nil {
			return fmt.Errorf("get inputPeer from name: %w", err)
		}

		switch p := inputPeer.(type) {
		case *tg.InputPeerUser, *tg.InputPeerChat:
			affectedMsgs, err = api.MessagesReadHistory(ctx, &tg.MessagesReadHistoryRequest{
				Peer:  inputPeer,
				MaxID: args.MaxID,
			})

		case *tg.InputPeerChannel:
			var ok bool
			ok, err = api.ChannelsReadHistory(ctx, &tg.ChannelsReadHistoryRequest{
				Channel: &tg.InputChannel{
					ChannelID:  p.ChannelID,
					AccessHash: p.AccessHash,
				},
				MaxID: args.MaxID,
			})
			if err != nil {
				return fmt.Errorf("failed to read channels: %w", err)
			}

			affectedMsgs = &tg.MessagesAffectedMessages{}
			if ok {
				affectedMsgs = &tg.MessagesAffectedMessages{
					Pts:      1,
					PtsCount: 1,
				}
			}
		default:
			return fmt.Errorf("unexpected input peer type: %T", p)
		}

		if err != nil {
			return fmt.Errorf("read history: %w", err)
		}

		return nil
	}); err != nil {
		return nil, fmt.Errorf("run client: %w", err)
	}

	res := "done"
	if affectedMsgs.PtsCount == 0 {
		res = "unread messages not found"
	}

	jsonData, err := json.Marshal(ReadResponse{Result: res})
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal response")
	}

	return mcp.NewToolResponse(mcp.NewTextContent(string(jsonData))), nil
}
