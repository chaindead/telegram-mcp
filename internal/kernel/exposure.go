package kernel

import (
	"fmt"
	"strings"
)

// Exposure decides which tools are registered, from TG_EXPOSED_TOOLS.
//
// Grammar (compatible with chigwell/telegram-mcp's TELEGRAM_EXPOSED_TOOLS):
//
//	<base>[+name,name...][-name,name...]...
//
// base is "default" (read and write tools, the default when empty),
// "read-only" (read tools) or "all" (every tool). "+" adds tools, "-" removes
// them; removal wins. Names match with or without the "tg_" prefix.
type Exposure struct {
	base  string
	plus  map[string]bool
	minus map[string]bool
}

const (
	exposureDefault  = "default"
	exposureReadOnly = "read-only"
	exposureAll      = "all"
)

// toolAliases maps chigwell tool names to the equivalent tool of this server,
// so chigwell-style TG_EXPOSED_TOOLS lists keep working.
var toolAliases = map[string]string{
	"get_me":                   "me",
	"search_public_chats":      "search_chats",
	"search_messages":          "search",
	"search_global":            "search",
	"export_chat_history":      "export",
	"list_folders":             "folders",
	"get_folder":               "folders",
	"reply_to_message":         "send_message",
	"send_scheduled_message":   "send_message",
	"forward_message":          "forward_messages",
	"upload_file":              "send_file",
	"add_chat_to_folder":       "folder_add",
	"delete_message":           "delete_messages",
	"get_invite_link":          "export_chat_invite",
	"import_chat_invite":       "join_chat_by_link",
	"delete_messages_bulk":     "delete_messages",
	"delete_scheduled_message": "delete_scheduled_messages",
	"remove_chat_from_folder":  "folder_remove",
	"save_draft":               "send",
	"mark_as_read":             "read",
	"mark_messages_read":       "read",
}

func toolKey(name string) string {
	key := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "tg_")
	if alias, ok := toolAliases[key]; ok {
		return alias
	}
	return key
}

// ParseExposure parses a TG_EXPOSED_TOOLS value.
func ParseExposure(s string) (Exposure, error) {
	e := Exposure{base: exposureDefault, plus: map[string]bool{}, minus: map[string]bool{}}

	s = strings.TrimSpace(s)
	i := strings.IndexAny(s, "+-")
	// "read-only" contains a "-"; skip it when it is the base.
	if strings.HasPrefix(strings.ToLower(s), exposureReadOnly) {
		i = strings.IndexAny(s[len(exposureReadOnly):], "+-")
		if i >= 0 {
			i += len(exposureReadOnly)
		}
	}

	base := s
	rest := ""
	if i >= 0 {
		base, rest = s[:i], s[i:]
	}

	switch b := strings.ToLower(strings.TrimSpace(base)); b {
	case "", exposureDefault:
		e.base = exposureDefault
	case exposureReadOnly, "readonly", "read":
		e.base = exposureReadOnly
	case exposureAll:
		e.base = exposureAll
	default:
		return Exposure{}, fmt.Errorf("TG_EXPOSED_TOOLS: unknown base %q (use default, read-only or all)", base)
	}

	for rest != "" {
		op := rest[0]
		rest = rest[1:]
		j := strings.IndexAny(rest, "+-")
		list := rest
		if j >= 0 {
			list, rest = rest[:j], rest[j:]
		} else {
			rest = ""
		}

		for _, name := range strings.Split(list, ",") {
			key := toolKey(name)
			if key == "" {
				continue
			}
			if op == '+' {
				e.plus[key] = true
			} else {
				e.minus[key] = true
			}
		}
	}

	return e, nil
}

// Allows reports whether a tool is exposed.
func (e Exposure) Allows(name string, tier Tier) bool {
	key := toolKey(name)
	if e.minus[key] {
		return false
	}
	if e.plus[key] {
		return true
	}

	switch e.base {
	case exposureAll:
		return true
	case exposureReadOnly:
		return tier == TierRead
	default:
		return tier <= TierWrite
	}
}

// Filter returns the exposed tools and the names in +/- lists that match no tool.
func (e Exposure) Filter(tools []Tool) (exposed []Tool, unknown []string) {
	known := map[string]bool{}
	for _, t := range tools {
		known[toolKey(t.Name)] = true
		if e.Allows(t.Name, t.Tier) {
			exposed = append(exposed, t)
		}
	}

	for _, set := range []map[string]bool{e.plus, e.minus} {
		for key := range set {
			if !known[key] {
				unknown = append(unknown, key)
			}
		}
	}

	return exposed, unknown
}
