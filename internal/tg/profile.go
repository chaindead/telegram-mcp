package tg

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// userStatus renders a user's last-seen status.
func userStatus(s tg.UserStatusClass) (status, lastSeen string) {
	switch v := s.(type) {
	case *tg.UserStatusOnline:
		return "online", ""
	case *tg.UserStatusOffline:
		return "offline", formatTime(v.WasOnline)
	case *tg.UserStatusRecently:
		return "recently", ""
	case *tg.UserStatusLastWeek:
		return "last_week", ""
	case *tg.UserStatusLastMonth:
		return "last_month", ""
	}
	return "hidden", ""
}

// fullUser loads users.getFullUser for a resolved user reference.
func (c *Client) fullUser(ctx context.Context, api *tg.Client, ref string) (*tg.UserFull, *tg.User, *entities, error) {
	_, iu, err := c.resolveUser(ctx, api, ref)
	if err != nil {
		return nil, nil, nil, err
	}
	res, err := api.UsersGetFullUser(ctx, iu)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("get full user: %w", err)
	}
	c.peers.Add(res.Users, res.Chats)
	e := newEntities(res.Users, res.Chats)
	u, ok := e.users[res.FullUser.ID]
	if !ok {
		return nil, nil, nil, errors.New("user not found in the response")
	}
	return &res.FullUser, u, e, nil
}

// ---- tg_get_full_user ----

type FullUserResponse struct {
	ChatRef
	FirstName           string   `json:"first_name,omitempty"`
	LastName            string   `json:"last_name,omitempty"`
	Phone               string   `json:"phone,omitempty"`
	Bio                 string   `json:"bio,omitempty"`
	Birthday            string   `json:"birthday,omitempty"`
	Status              string   `json:"status"`
	LastSeen            string   `json:"last_seen,omitempty"`
	PersonalChannel     *ChatRef `json:"personal_channel,omitempty"`
	CommonChatsCount    int      `json:"common_chats_count"`
	AdditionalUsernames []string `json:"additional_usernames,omitempty"`
	Language            string   `json:"language,omitempty"`
	PinnedMessageID     int      `json:"pinned_message_id,omitempty"`
	GiftsCount          int      `json:"gifts_count,omitempty"`
	PrivateForwardName  string   `json:"private_forward_name,omitempty"`
	Flags               []string `json:"flags,omitempty"`
	BusinessLocation    string   `json:"business_location,omitempty"`
	BusinessTimezone    string   `json:"business_timezone,omitempty"`
	BusinessIntro       string   `json:"business_intro,omitempty"`
}

func birthday(b tg.Birthday) string {
	if y, ok := b.GetYear(); ok {
		return fmt.Sprintf("%04d-%02d-%02d", y, b.Month, b.Day)
	}
	return fmt.Sprintf("--%02d-%02d", b.Month, b.Day)
}

// userFlags lists the true flags worth knowing about a user.
func userFlags(u *tg.User, f *tg.UserFull) []string {
	var out []string
	add := func(on bool, name string) {
		if on {
			out = append(out, name)
		}
	}
	add(u.Self, "self")
	add(u.Contact, "contact")
	add(u.MutualContact, "mutual_contact")
	add(u.CloseFriend, "close_friend")
	add(u.Bot, "bot")
	add(u.Verified, "verified")
	add(u.Premium, "premium")
	add(u.Scam, "scam")
	add(u.Fake, "fake")
	add(u.Restricted, "restricted")
	add(u.Deleted, "deleted")
	add(u.Support, "support")
	if f != nil {
		add(f.Blocked, "blocked_by_you")
		add(f.PhoneCallsAvailable, "calls_available")
		add(f.VoiceMessagesForbidden, "voice_messages_forbidden")
	}
	return out
}

// GetFullUser returns a user's profile: bio, birthday, status, personal channel and flags.
func (c *Client) GetFullUser(args UserArguments) (*mcp.ToolResponse, error) {
	var rsp FullUserResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		f, u, e, err := c.fullUser(ctx, api, args.User)
		if err != nil {
			return err
		}
		rsp.ChatRef, _ = e.chatRef(&tg.PeerUser{UserID: u.ID})
		rsp.FirstName, rsp.LastName, rsp.Phone, rsp.Language = u.FirstName, u.LastName, u.Phone, u.LangCode
		rsp.Bio, rsp.CommonChatsCount, rsp.PinnedMessageID = f.About, f.CommonChatsCount, f.PinnedMsgID
		rsp.Status, rsp.LastSeen = userStatus(u.Status)
		rsp.Flags = userFlags(u, f)
		for _, un := range u.Usernames {
			if un.Username != u.Username && un.Active {
				rsp.AdditionalUsernames = append(rsp.AdditionalUsernames, un.Username)
			}
		}
		if b, ok := f.GetBirthday(); ok {
			rsp.Birthday = birthday(b)
		}
		if id, ok := f.GetPersonalChannelID(); ok {
			ref, ok := e.chatRef(&tg.PeerChannel{ChannelID: id})
			if !ok {
				ref = ChatRef{ChatID: markedID(PeerKindChannel, id), Type: "channel"}
			}
			rsp.PersonalChannel = &ref
		}
		if n, ok := f.GetStargiftsCount(); ok {
			rsp.GiftsCount = n
		}
		if n, ok := f.GetPrivateForwardName(); ok {
			rsp.PrivateForwardName = n
		}
		if l, ok := f.GetBusinessLocation(); ok {
			rsp.BusinessLocation = l.Address
		}
		if h, ok := f.GetBusinessWorkHours(); ok {
			rsp.BusinessTimezone = h.TimezoneID
		}
		if in, ok := f.GetBusinessIntro(); ok {
			rsp.BusinessIntro = strings.TrimSpace(in.Title + " " + in.Description)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_user_status ----

type UserStatusResponse struct {
	User     ChatRef `json:"user"`
	Status   string  `json:"status"`
	LastSeen string  `json:"last_seen,omitempty"`
}

// GetUserStatus returns when a user was last online (as far as their privacy settings show).
func (c *Client) GetUserStatus(args UserArguments) (*mcp.ToolResponse, error) {
	var rsp UserStatusResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		_, iu, err := c.resolveUser(ctx, api, args.User)
		if err != nil {
			return err
		}
		users, err := api.UsersGetUsers(ctx, []tg.InputUserClass{iu})
		if err != nil {
			return fmt.Errorf("get user: %w", err)
		}
		c.peers.Add(users, nil)
		if len(users) == 0 {
			return errors.New("user not found")
		}
		u, ok := users[0].(*tg.User)
		if !ok {
			return errors.New("user not found")
		}
		rsp.User, _ = newEntities(users, nil).chatRef(&tg.PeerUser{UserID: u.ID})
		rsp.Status, rsp.LastSeen = userStatus(u.Status)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get user status: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_user_photos ----

type UserPhotosArguments struct {
	User  string `json:"user" jsonschema:"required,description=User: name from tg_dialogs\\, @username\\, t.me link or user id"`
	Limit int    `json:"limit,omitempty" jsonschema:"description=Max photos (default 10\\, max 100)"`
}

type PhotoInfo struct {
	ID    int64  `json:"id"`
	Date  string `json:"date"`
	Video bool   `json:"video,omitempty"`
}

type UserPhotosResponse struct {
	Results []PhotoInfo `json:"results"`
	Total   int         `json:"total"`
}

// GetUserPhotos lists a user's profile photos (ids and dates; download comes with the media tools).
func (c *Client) GetUserPhotos(args UserPhotosArguments) (*mcp.ToolResponse, error) {
	limit := clamp(args.Limit, 10, 100)
	rsp := UserPhotosResponse{Results: []PhotoInfo{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		_, iu, err := c.resolveUser(ctx, api, args.User)
		if err != nil {
			return err
		}
		raw, err := api.PhotosGetUserPhotos(ctx, &tg.PhotosGetUserPhotosRequest{UserID: iu, Limit: limit})
		if err != nil {
			return fmt.Errorf("get user photos: %w", err)
		}
		var photos []tg.PhotoClass
		switch v := raw.(type) {
		case *tg.PhotosPhotos:
			photos, rsp.Total = v.Photos, len(v.Photos)
		case *tg.PhotosPhotosSlice:
			photos, rsp.Total = v.Photos, v.Count
		}
		for _, pc := range photos {
			if p, ok := pc.(*tg.Photo); ok {
				rsp.Results = append(rsp.Results, PhotoInfo{ID: p.ID, Date: formatTime(p.Date), Video: len(p.VideoSizes) > 0})
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get user photos: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_bot_info ----

type BotInfoArguments struct {
	Bot string `json:"bot" jsonschema:"required,description=Bot: @username\\, name from tg_dialogs or user id"`
}

type BotCommandInfo struct {
	Command     string `json:"command"`
	Description string `json:"description,omitempty"`
}

type BotInfoResponse struct {
	Bot           ChatRef          `json:"bot"`
	Description   string           `json:"description,omitempty"`
	About         string           `json:"about,omitempty"`
	Commands      []BotCommandInfo `json:"commands,omitempty"`
	PrivacyPolicy string           `json:"privacy_policy_url,omitempty"`
	Verified      bool             `json:"verified,omitempty"`
}

// GetBotInfo returns a bot's description and commands.
func (c *Client) GetBotInfo(args BotInfoArguments) (*mcp.ToolResponse, error) {
	var rsp BotInfoResponse
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		f, u, e, err := c.fullUser(ctx, api, args.Bot)
		if err != nil {
			return err
		}
		if !u.Bot {
			return fmt.Errorf("%q is not a bot", args.Bot)
		}
		rsp.Bot, _ = e.chatRef(&tg.PeerUser{UserID: u.ID})
		rsp.About, rsp.Verified = f.About, u.Verified
		if bi, ok := f.GetBotInfo(); ok {
			rsp.Description = bi.Description
			rsp.PrivacyPolicy = bi.PrivacyPolicyURL
			for _, cmd := range bi.Commands {
				rsp.Commands = append(rsp.Commands, BotCommandInfo{Command: cmd.Command, Description: cmd.Description})
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get bot info: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_get_privacy_settings ----

var privacyKeys = []struct {
	name string
	key  tg.InputPrivacyKeyClass
}{
	{"last_seen", &tg.InputPrivacyKeyStatusTimestamp{}},
	{"phone_number", &tg.InputPrivacyKeyPhoneNumber{}},
	{"find_by_phone", &tg.InputPrivacyKeyAddedByPhone{}},
	{"profile_photo", &tg.InputPrivacyKeyProfilePhoto{}},
	{"bio", &tg.InputPrivacyKeyAbout{}},
	{"birthday", &tg.InputPrivacyKeyBirthday{}},
	{"forwards", &tg.InputPrivacyKeyForwards{}},
	{"calls", &tg.InputPrivacyKeyPhoneCall{}},
	{"voice_messages", &tg.InputPrivacyKeyVoiceMessages{}},
	{"group_invites", &tg.InputPrivacyKeyChatInvite{}},
}

func privacyKeyNames() string {
	names := make([]string, len(privacyKeys))
	for i, k := range privacyKeys {
		names[i] = k.name
	}
	return strings.Join(names, ", ")
}

// nolint:lll
type PrivacyArguments struct {
	Keys []string `json:"keys,omitempty" jsonschema:"description=Settings to read: last_seen\\, phone_number\\, find_by_phone\\, profile_photo\\, bio\\, birthday\\, forwards\\, calls\\, voice_messages\\, group_invites. Empty: all"`
}

type PrivacySetting struct {
	Key           string    `json:"key"`
	Default       string    `json:"default"`
	Allow         []string  `json:"allow,omitempty"`
	Disallow      []string  `json:"disallow,omitempty"`
	AllowUsers    []ChatRef `json:"allow_users,omitempty"`
	DisallowUsers []ChatRef `json:"disallow_users,omitempty"`
	AllowChats    []ChatRef `json:"allow_chats,omitempty"`
	DisallowChats []ChatRef `json:"disallow_chats,omitempty"`
}

type PrivacyResponse struct {
	Results []PrivacySetting `json:"results"`
}

func (e *entities) refs(kind string, ids []int64) []ChatRef {
	out := make([]ChatRef, 0, len(ids))
	for _, id := range ids {
		var p tg.PeerClass = &tg.PeerUser{UserID: id}
		if kind != PeerKindUser {
			if _, ok := e.chats[id]; ok {
				p = &tg.PeerChat{ChatID: id}
			} else {
				p = &tg.PeerChannel{ChannelID: id}
			}
		}
		ref, ok := e.chatRef(p)
		if !ok {
			k, i := peerKindID(p)
			ref = ChatRef{ChatID: markedID(k, i)}
		}
		out = append(out, ref)
	}
	return out
}

func privacySetting(name string, r *tg.AccountPrivacyRules) PrivacySetting {
	e := newEntities(r.Users, r.Chats)
	// Telegram stores "my contacts" as allow-contacts + disallow-all, so the
	// default is the widest allow rule present, not the last rule.
	s := PrivacySetting{Key: name, Default: "nobody"}
	for _, rule := range r.Rules {
		switch v := rule.(type) {
		case *tg.PrivacyValueAllowAll:
			s.Default = "everybody"
		case *tg.PrivacyValueAllowContacts:
			if s.Default != "everybody" {
				s.Default = "contacts"
			}
		case *tg.PrivacyValueDisallowAll:
		case *tg.PrivacyValueDisallowContacts:
			s.Disallow = append(s.Disallow, "contacts")
		case *tg.PrivacyValueAllowCloseFriends:
			s.Allow = append(s.Allow, "close_friends")
		case *tg.PrivacyValueAllowPremium:
			s.Allow = append(s.Allow, "premium")
		case *tg.PrivacyValueAllowBots:
			s.Allow = append(s.Allow, "bots")
		case *tg.PrivacyValueDisallowBots:
			s.Disallow = append(s.Disallow, "bots")
		case *tg.PrivacyValueAllowUsers:
			s.AllowUsers = append(s.AllowUsers, e.refs(PeerKindUser, v.Users)...)
		case *tg.PrivacyValueDisallowUsers:
			s.DisallowUsers = append(s.DisallowUsers, e.refs(PeerKindUser, v.Users)...)
		case *tg.PrivacyValueAllowChatParticipants:
			s.AllowChats = append(s.AllowChats, e.refs(PeerKindChat, v.Chats)...)
		case *tg.PrivacyValueDisallowChatParticipants:
			s.DisallowChats = append(s.DisallowChats, e.refs(PeerKindChat, v.Chats)...)
		}
	}
	return s
}

// GetPrivacySettings reads the account's privacy settings. It changes nothing.
func (c *Client) GetPrivacySettings(args PrivacyArguments) (*mcp.ToolResponse, error) {
	want := map[string]bool{}
	for _, k := range args.Keys {
		want[strings.ToLower(strings.TrimSpace(k))] = true
	}
	for k := range want {
		found := false
		for _, pk := range privacyKeys {
			found = found || pk.name == k
		}
		if !found {
			return nil, fmt.Errorf("unknown privacy key %q (use %s)", k, privacyKeyNames())
		}
	}

	rsp := PrivacyResponse{Results: []PrivacySetting{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		for _, pk := range privacyKeys {
			if len(want) > 0 && !want[pk.name] {
				continue
			}
			r, err := api.AccountGetPrivacy(ctx, pk.key)
			if tgerr.Is(err, "PRIVACY_KEY_INVALID") {
				continue
			}
			if err != nil {
				return fmt.Errorf("get privacy %s: %w", pk.name, err)
			}
			rsp.Results = append(rsp.Results, privacySetting(pk.name, r))
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to get privacy settings: %w", err)
	}
	return jsonResponse(rsp)
}
