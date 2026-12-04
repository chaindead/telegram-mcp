package account

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// Destructive profile and privacy tools (phase 3.4). They change the user's
// own account as everyone sees it, so each needs confirm=true and is hidden
// by default. bots.setBotCommands is left out: it works only for bot accounts.

const (
	maxNameLength  = 64
	maxAboutLength = 140
)

// ---- tg_update_profile ----

// nolint:lll
type UpdateProfileArguments struct {
	FirstName string `json:"first_name,omitempty" jsonschema:"description=New first name (empty keeps it)"`
	LastName  string `json:"last_name,omitempty" jsonschema:"description=New last name (empty keeps it; use clear_last_name to remove)"`
	About     string `json:"about,omitempty" jsonschema:"description=New bio (up to 70 characters\\, 140 with Premium; empty keeps it; use clear_about to remove)"`
	ClearLast bool   `json:"clear_last_name,omitempty" jsonschema:"description=Remove the last name"`
	ClearBio  bool   `json:"clear_about,omitempty" jsonschema:"description=Remove the bio"`
	kernel.Confirm
}

type ProfileResponse struct {
	Done      bool   `json:"done"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	About     string `json:"about,omitempty"`
	Note      string `json:"note,omitempty"`
}

func (c *Module) UpdateProfile(args UpdateProfileArguments) (*mcp.ToolResponse, error) {
	first, last, about := strings.TrimSpace(args.FirstName), strings.TrimSpace(args.LastName), strings.TrimSpace(args.About)
	if first == "" && last == "" && about == "" && !args.ClearLast && !args.ClearBio {
		return nil, errors.New("nothing to change: give first_name, last_name, about, clear_last_name or clear_about")
	}
	if (last != "" && args.ClearLast) || (about != "" && args.ClearBio) {
		return nil, errors.New("give a new value or clear it, not both")
	}
	if utf8.RuneCountInString(first) > maxNameLength || utf8.RuneCountInString(last) > maxNameLength {
		return nil, fmt.Errorf("names: up to %d characters", maxNameLength)
	}
	if utf8.RuneCountInString(about) > maxAboutLength {
		return nil, fmt.Errorf("about: up to %d characters", maxAboutLength)
	}

	req := &tg.AccountUpdateProfileRequest{}
	if first != "" {
		req.SetFirstName(first)
	}
	if last != "" || args.ClearLast {
		req.SetLastName(last)
	}
	if about != "" || args.ClearBio {
		req.SetAbout(about)
	}

	var rsp ProfileResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		res, err := api.AccountUpdateProfile(ctx, req)
		if err != nil {
			if kernel.IsNotModified(err) || strings.Contains(err.Error(), "ABOUT_NOT_MODIFIED") {
				rsp.Done, rsp.Note = true, "already like that: nothing changed"
				return nil
			}
			return fmt.Errorf("update profile: %w", err)
		}
		rsp.Done = true
		if u, ok := res.(*tg.User); ok {
			rsp.FirstName, rsp.LastName = u.FirstName, u.LastName
		}
		if about != "" {
			rsp.About = about
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to update profile: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_set_profile_photo / tg_delete_profile_photo ----

// nolint:lll
type ProfilePhotoArguments struct {
	File string `json:"file" jsonschema:"required,description=jpg or png inside the upload folder (see tg_list_upload_files)"`
	kernel.Confirm
}

type ProfilePhotoResponse struct {
	Done    bool    `json:"done"`
	PhotoID string  `json:"photo_id,omitempty"`
	Deleted []int64 `json:"deleted,omitempty"`
	Note    string  `json:"note,omitempty"`
}

func (c *Module) SetProfilePhoto(args ProfilePhotoArguments) (*mcp.ToolResponse, error) {
	uf, err := c.UploadPath(args.File)
	if err != nil {
		return nil, err
	}
	if ext := strings.ToLower(uf.Name[strings.LastIndex(uf.Name, ".")+1:]); ext != "jpg" && ext != "jpeg" && ext != "png" {
		return nil, errors.New("a profile photo must be a jpg or png file")
	}
	var rsp ProfilePhotoResponse
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		f, err := kernel.NewUploader(api).FromPath(ctx, uf.Path)
		if err != nil {
			return fmt.Errorf("upload: %w", err)
		}
		req := &tg.PhotosUploadProfilePhotoRequest{}
		req.SetFile(f)
		res, err := api.PhotosUploadProfilePhoto(ctx, req)
		if err != nil {
			return fmt.Errorf("set photo: %w", err)
		}
		rsp.Done = true
		if p, ok := res.Photo.(*tg.Photo); ok {
			rsp.PhotoID = strconv.FormatInt(p.ID, 10)
		}
		rsp.Note = "the new photo is now your current one; earlier photos stay in your profile"
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to set profile photo: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// nolint:lll
type DeleteProfilePhotoArguments struct {
	PhotoIDs []string `json:"photo_ids,omitempty" jsonschema:"description=Photo ids from tg_get_user_photos with user me; empty deletes only the current photo"`
	kernel.Confirm
}

func (c *Module) DeleteProfilePhoto(args DeleteProfilePhotoArguments) (*mcp.ToolResponse, error) {
	want := map[int64]bool{}
	for _, s := range args.PhotoIDs {
		id, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("photo id %q is not a number", s)
		}
		want[id] = true
	}
	var rsp ProfilePhotoResponse
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		raw, err := api.PhotosGetUserPhotos(ctx, &tg.PhotosGetUserPhotosRequest{UserID: &tg.InputUserSelf{}, Limit: 100})
		if err != nil {
			return fmt.Errorf("get photos: %w", err)
		}
		var photos []tg.PhotoClass
		switch v := raw.(type) {
		case *tg.PhotosPhotos:
			photos = v.Photos
		case *tg.PhotosPhotosSlice:
			photos = v.Photos
		}
		var in []tg.InputPhotoClass
		for i, pc := range photos {
			p, ok := pc.(*tg.Photo)
			if !ok {
				continue
			}
			if (len(want) == 0 && i == 0) || want[p.ID] {
				in = append(in, &tg.InputPhoto{ID: p.ID, AccessHash: p.AccessHash, FileReference: p.FileReference})
				delete(want, p.ID)
			}
		}
		if len(want) > 0 {
			return fmt.Errorf("%d of the photo ids are not your profile photos", len(want))
		}
		if len(in) == 0 {
			rsp.Done, rsp.Note = true, "you have no profile photo"
			return nil
		}
		deleted, err := api.PhotosDeletePhotos(ctx, in)
		if err != nil {
			return fmt.Errorf("delete photos: %w", err)
		}
		rsp.Done, rsp.Deleted = true, deleted
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to delete profile photo: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

// ---- tg_set_privacy_settings ----

// nolint:lll
type SetPrivacyArguments struct {
	Key               string   `json:"key" jsonschema:"required,description=Setting: last_seen\\, phone_number\\, find_by_phone\\, profile_photo\\, bio\\, birthday\\, forwards\\, calls\\, voice_messages or group_invites"`
	Default           string   `json:"default" jsonschema:"required,enum=everybody,enum=contacts,enum=nobody,description=Who may by default"`
	AllowUsers        []string `json:"allow_users,omitempty" jsonschema:"description=Exceptions: users who may anyway"`
	DisallowUsers     []string `json:"disallow_users,omitempty" jsonschema:"description=Exceptions: users who may not anyway"`
	AllowChats        []string `json:"allow_chats,omitempty" jsonschema:"description=Exceptions: members of these groups may"`
	DisallowChats     []string `json:"disallow_chats,omitempty" jsonschema:"description=Exceptions: members of these groups may not"`
	ReplaceExceptions bool     `json:"replace_exceptions,omitempty" jsonschema:"description=Drop the existing exceptions instead of keeping them"`
	kernel.Confirm
}

func privacyKey(name string) (tg.InputPrivacyKeyClass, bool) {
	for _, pk := range privacyKeys {
		if pk.name == strings.ToLower(strings.TrimSpace(name)) {
			return pk.key, true
		}
	}
	return nil, false
}

// keptExceptions turns the current exception rules back into input rules
// (the default rules are left out: the new default replaces them).
func keptExceptions(r *tg.AccountPrivacyRules) []tg.InputPrivacyRuleClass {
	users := map[int64]*tg.User{}
	for _, uc := range r.Users {
		if u, ok := uc.(*tg.User); ok {
			users[u.ID] = u
		}
	}
	inputUsers := func(ids []int64) []tg.InputUserClass {
		out := make([]tg.InputUserClass, 0, len(ids))
		for _, id := range ids {
			if u, ok := users[id]; ok {
				out = append(out, &tg.InputUser{UserID: id, AccessHash: u.AccessHash})
			}
		}
		return out
	}
	var out []tg.InputPrivacyRuleClass
	for _, rule := range r.Rules {
		switch v := rule.(type) {
		case *tg.PrivacyValueAllowUsers:
			out = append(out, &tg.InputPrivacyValueAllowUsers{Users: inputUsers(v.Users)})
		case *tg.PrivacyValueDisallowUsers:
			out = append(out, &tg.InputPrivacyValueDisallowUsers{Users: inputUsers(v.Users)})
		case *tg.PrivacyValueAllowChatParticipants:
			out = append(out, &tg.InputPrivacyValueAllowChatParticipants{Chats: v.Chats})
		case *tg.PrivacyValueDisallowChatParticipants:
			out = append(out, &tg.InputPrivacyValueDisallowChatParticipants{Chats: v.Chats})
		case *tg.PrivacyValueDisallowContacts:
			out = append(out, &tg.InputPrivacyValueDisallowContacts{})
		case *tg.PrivacyValueAllowCloseFriends:
			out = append(out, &tg.InputPrivacyValueAllowCloseFriends{})
		case *tg.PrivacyValueAllowPremium:
			out = append(out, &tg.InputPrivacyValueAllowPremium{})
		case *tg.PrivacyValueAllowBots:
			out = append(out, &tg.InputPrivacyValueAllowBots{})
		case *tg.PrivacyValueDisallowBots:
			out = append(out, &tg.InputPrivacyValueDisallowBots{})
		}
	}
	return out
}

func defaultRules(def string) ([]tg.InputPrivacyRuleClass, error) {
	switch strings.ToLower(strings.TrimSpace(def)) {
	case "everybody":
		return []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueAllowAll{}}, nil
	case "contacts":
		return []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueAllowContacts{}, &tg.InputPrivacyValueDisallowAll{}}, nil
	case "nobody":
		return []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueDisallowAll{}}, nil
	}
	return nil, fmt.Errorf("default %q: use everybody, contacts or nobody", def)
}

func (c *Module) SetPrivacySettings(args SetPrivacyArguments) (*mcp.ToolResponse, error) {
	key, ok := privacyKey(args.Key)
	if !ok {
		return nil, fmt.Errorf("unknown key %q (use %s)", args.Key, privacyKeyNames())
	}
	base, err := defaultRules(args.Default)
	if err != nil {
		return nil, err
	}

	var rsp PrivacySetting
	err = c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var rules []tg.InputPrivacyRuleClass
		if !args.ReplaceExceptions {
			current, err := api.AccountGetPrivacy(ctx, key)
			if err != nil {
				return fmt.Errorf("read current setting: %w", err)
			}
			rules = keptExceptions(current)
		}

		users := func(names []string) ([]tg.InputUserClass, error) {
			list, _, err := c.ResolveOtherUsers(ctx, api, names)
			return list, err
		}
		chats := func(names []string) ([]int64, error) {
			var ids []int64
			for _, n := range names {
				p, err := c.ResolveTarget(ctx, api, n, kernel.TierDestructive)
				if err != nil {
					return nil, fmt.Errorf("resolve %q: %w", n, err)
				}
				switch v := p.(type) {
				case *tg.InputPeerChat:
					ids = append(ids, v.ChatID)
				case *tg.InputPeerChannel:
					ids = append(ids, v.ChannelID)
				default:
					return nil, fmt.Errorf("%q is not a group", n)
				}
			}
			return ids, nil
		}
		if len(args.AllowUsers) > 0 {
			u, err := users(args.AllowUsers)
			if err != nil {
				return err
			}
			rules = append(rules, &tg.InputPrivacyValueAllowUsers{Users: u})
		}
		if len(args.DisallowUsers) > 0 {
			u, err := users(args.DisallowUsers)
			if err != nil {
				return err
			}
			rules = append(rules, &tg.InputPrivacyValueDisallowUsers{Users: u})
		}
		if len(args.AllowChats) > 0 {
			ids, err := chats(args.AllowChats)
			if err != nil {
				return err
			}
			rules = append(rules, &tg.InputPrivacyValueAllowChatParticipants{Chats: ids})
		}
		if len(args.DisallowChats) > 0 {
			ids, err := chats(args.DisallowChats)
			if err != nil {
				return err
			}
			rules = append(rules, &tg.InputPrivacyValueDisallowChatParticipants{Chats: ids})
		}
		rules = append(rules, base...)

		res, err := api.AccountSetPrivacy(ctx, &tg.AccountSetPrivacyRequest{Key: key, Rules: rules})
		if err != nil {
			return fmt.Errorf("set privacy: %w", err)
		}
		rsp = privacySetting(strings.ToLower(strings.TrimSpace(args.Key)), res)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to set privacy: %w", err)
	}
	return kernel.JSONResponse(rsp)
}
