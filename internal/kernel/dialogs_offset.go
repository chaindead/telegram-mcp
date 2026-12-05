package kernel

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gotd/td/tg"
)

// OffsetEnd is returned when there are no more dialogs to page through.
const OffsetEnd = "end"

// DialogsOffset is the continuation point for messages.getDialogs.
//
// Encoded as "<type>_<id>_<access_hash>_<msg_id>_<date>". Underscores are used
// because access hashes can be negative.
type DialogsOffset struct {
	MsgID int `json:"msg_id"`
	Date  int `json:"offset_date"`
	Peer  tg.InputPeerClass
}

func (o DialogsOffset) MarshalJSON() ([]byte, error) {
	return json.Marshal(o.String())
}

func (o *DialogsOffset) String() string {
	var (
		id, hash int64
		peerType string
	)
	switch p := o.Peer.(type) {
	case *tg.InputPeerUser:
		peerType, id, hash = "user", p.UserID, p.AccessHash
	case *tg.InputPeerChannel:
		peerType, id, hash = "chan", p.ChannelID, p.AccessHash
	case *tg.InputPeerChat:
		peerType, id = "chat", p.ChatID
	}

	if id == 0 {
		return OffsetEnd
	}

	return fmt.Sprintf("%s_%d_%d_%d_%d", peerType, id, hash, o.MsgID, o.Date)
}

func (o *DialogsOffset) UnmarshalJSON(data []byte) error {
	raw := strings.Trim(strings.TrimSpace(string(data)), `"`)

	parts := strings.Split(raw, "_")
	if len(parts) != 5 {
		return fmt.Errorf("invalid offset format %q", raw)
	}

	nums := make([]int64, 4)
	for i, s := range parts[1:] {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return fmt.Errorf("invalid offset part %q: %w", s, err)
		}
		nums[i] = n
	}
	id, hash := nums[0], nums[1]

	switch parts[0] {
	case "user":
		o.Peer = &tg.InputPeerUser{UserID: id, AccessHash: hash}
	case "chan":
		o.Peer = &tg.InputPeerChannel{ChannelID: id, AccessHash: hash}
	case "chat":
		o.Peer = &tg.InputPeerChat{ChatID: id}
	default:
		return fmt.Errorf("unknown peer type %q", parts[0])
	}

	o.MsgID = int(nums[2])
	o.Date = int(nums[3])

	return nil
}
