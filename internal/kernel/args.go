// Argument and result types shared by the tools of several modules.

package kernel

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

type EmptyArguments struct{}

func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ---- tg_get_chat / tg_get_full_chat ----

// nolint:lll
type ChatArguments struct {
	Chat string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link\\, marked id (-100…) or \"me\""`
}

// ---- tg_get_message_read_by ----

// nolint:lll
type MessageRefArguments struct {
	Chat      string `json:"chat" jsonschema:"required,description=Chat: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	MessageID int    `json:"message_id" jsonschema:"required,description=Message id (from tg_dialog)"`
}

const MuteForever = math.MaxInt32

// MuteUntil turns "8h", "2d" or "forever" into a unix time.
func MuteUntil(s string, now time.Time) (int, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" || s == "forever" {
		return MuteForever, nil
	}
	var d time.Duration
	if days, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.Atoi(days)
		if err != nil {
			return 0, fmt.Errorf("for %q: use e.g. 1h, 8h, 2d or forever", s)
		}
		d = time.Duration(n) * 24 * time.Hour
	} else {
		var err error
		if d, err = time.ParseDuration(s); err != nil {
			return 0, fmt.Errorf("for %q: use e.g. 1h, 8h, 2d or forever", s)
		}
	}
	if d < time.Minute || d > 366*24*time.Hour {
		return 0, errors.New("for: between 1 minute and 1 year, or forever")
	}
	return int(now.Add(d).Unix()), nil
}

// ---- tg_mark_topic_as_read ----

// nolint:lll
type TopicArguments struct {
	Chat    string `json:"chat" jsonschema:"required,description=Forum supergroup: name from tg_dialogs\\, @username\\, t.me link or marked id"`
	TopicID int    `json:"topic_id" jsonschema:"required,description=Topic id (from tg_list_topics)"`
}
