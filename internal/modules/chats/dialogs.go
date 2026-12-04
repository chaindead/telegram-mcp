package chats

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

// nolint:lll
type DialogsArguments struct {
	Offset     string `json:"offset,omitempty" jsonschema:"description=Offset for continuation"`
	OnlyUnread bool   `json:"only_unread,omitempty" jsonschema:"description=Include only dialogs with unread mark"`
}

type DialogsResponse struct {
	Dialogs []kernel.DialogInfo  `json:"dialogs"`
	Offset  kernel.DialogsOffset `json:"offset"`
}

// GetDialogs returns a list of dialogs (chats, channels, groups)
func (c *Module) GetDialogs(args DialogsArguments) (*mcp.ToolResponse, error) {
	var offset kernel.DialogsOffset
	if args.Offset == kernel.OffsetEnd {
		return nil, errors.New("no more dialogs: previous page was the last one")
	}
	if args.Offset != "" {
		if err := offset.UnmarshalJSON([]byte(args.Offset)); err != nil {
			return nil, errors.Wrap(err, "failed to unmarshal offset")
		}
	}
	if offset.Peer == nil {
		offset.Peer = &tg.InputPeerEmpty{}
	}

	var (
		dc      tg.MessagesDialogsClass
		visible func(kind string, id int64) bool
	)
	if err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) (err error) {
		if visible, err = c.VisibleFunc(ctx, api); err != nil {
			return err
		}
		dc, err = api.MessagesGetDialogs(ctx, &tg.MessagesGetDialogsRequest{
			OffsetPeer: offset.Peer,
			OffsetID:   offset.MsgID,
			OffsetDate: offset.Date,
			Limit:      kernel.DefaultDialogsLimit,
		})
		if err != nil {
			return fmt.Errorf("failed to get dialogs: %w", err)
		}

		// Debug
		//jsonData, _ := json.Marshal(dc)
		//log.Info().RawJSON("dialogs", cleanJSON(jsonData)).Msg("dialogs")

		return nil
	}); err != nil {
		return nil, errors.Wrap(err, "failed to get dialogs")
	}

	d, err := kernel.NewDialogs(dc, args.OnlyUnread)
	if err != nil {
		return nil, errors.Wrap(err, "failed to get dialogs")
	}
	c.Peers.Add(d.Users, d.Chats)
	d.Visible = visible

	rsp := DialogsResponse{
		Dialogs: d.Info(),
		Offset:  d.Offset(),
	}

	jsonData, err := json.Marshal(rsp)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal response")
	}

	return mcp.NewToolResponse(mcp.NewTextContent(string(jsonData))), nil
}
