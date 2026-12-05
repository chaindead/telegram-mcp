// Members of groups and channels and the admin log, as tools return them.

package kernel

import (
	"reflect"
	"strings"
	"unicode"

	"github.com/gotd/td/tg"
)

// Participant is one member of a group or channel.
type Participant struct {
	User         ChatRef         `json:"user"`
	Role         string          `json:"role"`
	Rank         string          `json:"rank,omitempty"`
	JoinedAt     string          `json:"joined_at,omitempty"`
	InviterID    int64           `json:"inviter_id,omitempty"`
	AdminRights  map[string]bool `json:"admin_rights,omitempty"`
	BannedRights map[string]any  `json:"banned_rights,omitempty"`
}

// Snake converts a Go field name to snake_case: ViewMessages -> view_messages.
func Snake(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i, r := range rs {
		if unicode.IsUpper(r) {
			if i > 0 && (unicode.IsLower(rs[i-1]) || (i+1 < len(rs) && unicode.IsLower(rs[i+1]))) {
				b.WriteByte('_')
			}
			r = unicode.ToLower(r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// boolFields lists the true/false flags of a rights struct.
func boolFields(v any) map[string]bool {
	out := map[string]bool{}
	rv := reflect.Indirect(reflect.ValueOf(v))
	for i := 0; i < rv.NumField(); i++ {
		if f := rv.Field(i); f.Kind() == reflect.Bool {
			out[Snake(rv.Type().Field(i).Name)] = f.Bool()
		}
	}
	return out
}

func bannedRights(r tg.ChatBannedRights) map[string]any {
	out := map[string]any{}
	for k, v := range boolFields(&r) {
		out[k] = v
	}
	if r.UntilDate > 0 && r.UntilDate < 2_000_000_000 {
		out["until"] = FormatTime(r.UntilDate)
	}
	return out
}

func (e *Entities) UserRef(id int64) ChatRef {
	if ref, ok := e.ChatRef(&tg.PeerUser{UserID: id}); ok {
		return ref
	}
	return ChatRef{ChatID: id, Type: "user"}
}

func DateOrEmpty(d int) string {
	if d <= 0 {
		return ""
	}
	return FormatTime(d)
}

// ChannelParticipant converts a supergroup or channel participant.
func (e *Entities) ChannelParticipant(p tg.ChannelParticipantClass) (Participant, int64) {
	switch v := p.(type) {
	case *tg.ChannelParticipant:
		return Participant{User: e.UserRef(v.UserID), Role: "member", JoinedAt: DateOrEmpty(v.Date)}, v.UserID
	case *tg.ChannelParticipantSelf:
		return Participant{User: e.UserRef(v.UserID), Role: "member", JoinedAt: DateOrEmpty(v.Date), InviterID: v.InviterID}, v.UserID
	case *tg.ChannelParticipantCreator:
		return Participant{User: e.UserRef(v.UserID), Role: "creator", Rank: v.Rank, AdminRights: boolFields(&v.AdminRights)}, v.UserID
	case *tg.ChannelParticipantAdmin:
		return Participant{User: e.UserRef(v.UserID), Role: "admin", Rank: v.Rank, JoinedAt: DateOrEmpty(v.Date), InviterID: v.InviterID, AdminRights: boolFields(&v.AdminRights)}, v.UserID
	case *tg.ChannelParticipantBanned:
		kind, id := PeerKindID(v.Peer)
		ref, ok := e.ChatRef(v.Peer)
		if !ok {
			ref = ChatRef{ChatID: MarkedID(kind, id)}
		}
		role := "restricted"
		if v.BannedRights.ViewMessages {
			role = "banned"
		} else if v.Left {
			role = "left"
		}
		return Participant{User: ref, Role: role, JoinedAt: DateOrEmpty(v.Date), BannedRights: bannedRights(v.BannedRights)}, id
	case *tg.ChannelParticipantLeft:
		kind, id := PeerKindID(v.Peer)
		ref, ok := e.ChatRef(v.Peer)
		if !ok {
			ref = ChatRef{ChatID: MarkedID(kind, id)}
		}
		return Participant{User: ref, Role: "left"}, id
	}
	return Participant{Role: "unknown"}, 0
}

func (e *Entities) ChatParticipant(p tg.ChatParticipantClass) Participant {
	switch v := p.(type) {
	case *tg.ChatParticipantCreator:
		return Participant{User: e.UserRef(v.UserID), Role: "creator"}
	case *tg.ChatParticipantAdmin:
		return Participant{User: e.UserRef(v.UserID), Role: "admin", JoinedAt: DateOrEmpty(v.Date), InviterID: v.InviterID}
	case *tg.ChatParticipant:
		return Participant{User: e.UserRef(v.UserID), Role: "member", JoinedAt: DateOrEmpty(v.Date), InviterID: v.InviterID}
	}
	return Participant{Role: "unknown"}
}

// EventDetails turns an admin log action into plain JSON values.
func (e *Entities) EventDetails(a tg.ChannelAdminLogEventActionClass) map[string]any {
	out := map[string]any{}
	rv := reflect.Indirect(reflect.ValueOf(a))
	if rv.Kind() != reflect.Struct {
		return nil
	}
	for i := 0; i < rv.NumField(); i++ {
		name, f := rv.Type().Field(i).Name, rv.Field(i)
		if name == "Flags" || !f.CanInterface() {
			continue
		}
		if v := e.detailValue(f.Interface()); v != nil {
			out[Snake(name)] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (e *Entities) detailValue(v any) any {
	switch x := v.(type) {
	case string:
		if x == "" {
			return nil
		}
		return Truncate(x, 300)
	case bool:
		return x
	case int, int64:
		return x
	case tg.MessageClass:
		if m, ok := x.(*tg.Message); ok {
			out := map[string]any{"id": m.ID, "date": FormatTime(m.Date)}
			if m.Message != "" {
				out["text"] = Truncate(m.Message, 300)
			}
			if t := MediaType(m.Media); t != "" {
				out["media"] = t
			}
			return out
		}
		return map[string]any{"id": x.GetID()}
	case tg.ChannelParticipantClass:
		pt, _ := e.ChannelParticipant(x)
		return map[string]any{"user": pt.User, "role": pt.Role}
	case tg.PeerClass:
		ref, ok := e.ChatRef(x)
		if !ok {
			kind, id := PeerKindID(x)
			return MarkedID(kind, id)
		}
		return ref
	case tg.ChatBannedRights:
		return bannedRights(x)
	case tg.ChatAdminRights:
		return boolFields(&x)
	case tg.ReactionClass:
		return ReactionString(x)
	case tg.ChatReactionsClass:
		return x.TypeName()
	case []string:
		if len(x) == 0 {
			return nil
		}
		return x
	}
	return nil
}
