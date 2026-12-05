// Users: resolving them, their status, and the account itself.

package kernel

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

type AccountInfo struct {
	Label    string `json:"label"`
	Default  bool   `json:"default,omitempty"`
	ID       int64  `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Username string `json:"username,omitempty"`
	Premium  bool   `json:"premium,omitempty"`
	Bot      bool   `json:"bot,omitempty"`
	Status   string `json:"status"`
}

// Label returns the account label of this client.
func (c *Client) Label() string {
	if c.AccountLabel == "" {
		return DefaultAccount
	}
	return c.AccountLabel
}

func (c *Client) AccountInfo() (AccountInfo, error) {
	info := AccountInfo{Label: c.Label()}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		users, err := api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}})
		if err != nil {
			return err
		}
		for _, u := range users {
			self, ok := u.(*tg.User)
			if !ok {
				continue
			}
			status, _ := UserStatus(self.Status)
			name := strings.TrimSpace(self.FirstName + " " + self.LastName)
			if name == "" {
				name = "Unknown"
			}
			info.ID, info.Name, info.Username, info.Premium, info.Bot, info.Status = self.ID, name, self.Username, self.Premium, self.Bot, status
		}
		return nil
	})
	return info, err
}

// UserStatus renders a user's last-seen status.
func UserStatus(s tg.UserStatusClass) (status, lastSeen string) {
	switch v := s.(type) {
	case *tg.UserStatusOnline:
		return "online", ""
	case *tg.UserStatusOffline:
		return "offline", FormatTime(v.WasOnline)
	case *tg.UserStatusRecently:
		return "recently", ""
	case *tg.UserStatusLastWeek:
		return "last_week", ""
	case *tg.UserStatusLastMonth:
		return "last_month", ""
	}
	return "hidden", ""
}

func (e *Entities) Refs(kind string, ids []int64) []ChatRef {
	out := make([]ChatRef, 0, len(ids))
	for _, id := range ids {
		var p tg.PeerClass = &tg.PeerUser{UserID: id}
		if kind != PeerKindUser {
			if _, ok := e.Chats[id]; ok {
				p = &tg.PeerChat{ChatID: id}
			} else {
				p = &tg.PeerChannel{ChannelID: id}
			}
		}
		ref, ok := e.ChatRef(p)
		if !ok {
			k, i := PeerKindID(p)
			ref = ChatRef{ChatID: MarkedID(k, i)}
		}
		out = append(out, ref)
	}
	return out
}

// ---- tg_get_contact_chats ----

type UserArguments struct {
	User string `json:"user" jsonschema:"required,description=User: name from tg_dialogs\\, @username\\, t.me link or user id"`
}

// ResolveUser resolves a user reference and returns its InputPeer and InputUser.
func (c *Client) ResolveUser(ctx context.Context, api *tg.Client, ref string) (tg.InputPeerClass, tg.InputUserClass, error) {
	p, err := c.ResolvePeer(ctx, api, ref)
	if err != nil {
		return nil, nil, err
	}
	u, ok := InputUser(p)
	if !ok {
		return nil, nil, fmt.Errorf("%q is not a user", ref)
	}
	return p, u, nil
}

var e164 = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)

func NormalizePhone(s string) (string, error) {
	p := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "", ".", "").Replace(strings.TrimSpace(s))
	if !e164.MatchString(p) {
		return "", errors.New("phone must be an international number starting with + and the country code, 7 to 15 digits")
	}
	return p[1:], nil
}

// ResolveOtherUsers resolves names to users other than yourself.
func (c *Client) ResolveOtherUsers(ctx context.Context, api *tg.Client, names []string) ([]tg.InputUserClass, []tg.InputPeerClass, error) {
	users := make([]tg.InputUserClass, 0, len(names))
	peers := make([]tg.InputPeerClass, 0, len(names))
	for _, n := range names {
		p, err := c.ResolveTarget(ctx, api, n, TierDestructive)
		if err != nil {
			return nil, nil, fmt.Errorf("resolve %q: %w", n, err)
		}
		u, ok := InputUser(p)
		if _, self := p.(*tg.InputPeerSelf); !ok || self {
			return nil, nil, fmt.Errorf("%q is not another user", n)
		}
		users = append(users, u)
		peers = append(peers, p)
	}
	return users, peers, nil
}
