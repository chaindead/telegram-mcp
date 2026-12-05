package contacts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"
	mcp "github.com/metoro-io/mcp-golang"
)

// Contact write tools and local contact aliases (phase 2.4).

// ---- tg_add_contact ----

// nolint:lll
type AddContactArguments struct {
	User       string `json:"user,omitempty" jsonschema:"description=User to add: name from tg_dialogs\\, @username\\, link or marked id"`
	Phone      string `json:"phone,omitempty" jsonschema:"description=Instead of user: phone number in international format (+380…). Counts as a phone lookup (daily capped)"`
	FirstName  string `json:"first_name" jsonschema:"required,description=First name to save the contact under"`
	LastName   string `json:"last_name,omitempty" jsonschema:"description=Last name to save the contact under"`
	SharePhone bool   `json:"share_phone,omitempty" jsonschema:"description=Let this user see your phone number"`
}

func (c *Module) AddContact(args AddContactArguments) (*mcp.ToolResponse, error) {
	if (args.User == "") == (args.Phone == "") {
		return nil, errors.New("give either user or phone")
	}
	first, last := strings.TrimSpace(args.FirstName), strings.TrimSpace(args.LastName)
	if first == "" {
		return nil, errors.New("first_name is empty")
	}
	var phone string
	if args.Phone != "" {
		var err error
		if phone, err = kernel.NormalizePhone(args.Phone); err != nil {
			return nil, err
		}
	}

	var rsp ContactInfo
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		var users []tg.UserClass
		if phone == "" {
			peer, err := c.ResolveTarget(ctx, api, args.User, kernel.TierWrite)
			if err != nil {
				return err
			}
			in, ok := kernel.InputUser(peer)
			if !ok {
				return errors.New("only users can be contacts")
			}
			if _, self := peer.(*tg.InputPeerSelf); self {
				return errors.New("you cannot add yourself")
			}
			updates, err := api.ContactsAddContact(ctx, &tg.ContactsAddContactRequest{
				ID: in, FirstName: first, LastName: last, AddPhonePrivacyException: args.SharePhone,
			})
			if err != nil {
				return fmt.Errorf("add contact: %w", err)
			}
			if u, ok := updates.(*tg.Updates); ok {
				users = u.Users
			}
		} else {
			if err := c.phones.Take(); err != nil {
				return err
			}
			cid, err := kernel.RandomID()
			if err != nil {
				return err
			}
			res, err := api.ContactsImportContacts(ctx, []tg.InputPhoneContact{{ClientID: cid, Phone: phone, FirstName: first, LastName: last}})
			switch {
			case tgerr.Is(err, "PHONE_NUMBER_INVALID"):
				return errors.New("Telegram rejected this phone number as invalid")
			case err != nil:
				return fmt.Errorf("import contact: %w", err)
			}
			if len(res.Imported) == 0 {
				return errors.New("no Telegram user found for this number, or the owner's privacy settings hide it")
			}
			users = res.Users
		}
		c.Peers.Add(users, nil)
		c.contacts.reset()
		for _, uc := range users {
			if u, ok := uc.(*tg.User); ok && !u.Self {
				rsp = contactInfo(u, u.MutualContact)
				return nil
			}
		}
		rsp = ContactInfo{ChatRef: kernel.ChatRef{Name: args.User, Title: strings.TrimSpace(first + " " + last), Type: "user"}}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to add contact: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

func (cc *contactsCache) reset() {
	cc.mu.Lock()
	cc.res = nil
	cc.mu.Unlock()
}

// ---- contact aliases ----

// aliasStore keeps local nicknames for users ("mom", "boss"). They exist
// only on this machine and are accepted wherever a chat name is.
type AliasStore struct {
	mu      sync.Mutex
	db      *sql.DB
	account string
	entries map[string]ContactAlias // key: lower-case alias
}

type ContactAlias struct {
	Alias string `json:"alias"`
	Chat  string `json:"chat"`
	Title string `json:"title,omitempty"`
	Added string `json:"added,omitempty"`
}

var aliasPattern = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _.-]{0,31}$`)

// reservedAlias reports names that would shadow other forms the resolver accepts.
func reservedAlias(a string) bool {
	switch strings.ToLower(a) {
	case "me", "self", "saved", "saved messages":
		return true
	}
	if _, _, ok := kernel.ParseNumericID(a); ok {
		return true
	}
	return false
}

func newAliasStore(db *sql.DB, account string) (*AliasStore, error) {
	s := &AliasStore{db: db, account: account, entries: map[string]ContactAlias{}}
	if db == nil {
		return s, nil
	}
	if err := kernel.EnsureAccountTables(db); err != nil {
		return nil, err
	}
	rows, err := db.Query(`SELECT alias, chat, title, added_at FROM contact_aliases WHERE account = ?`, account)
	if err != nil {
		return nil, fmt.Errorf("load contact_aliases: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a ContactAlias
		var at int64
		if err := rows.Scan(&a.Alias, &a.Chat, &a.Title, &at); err != nil {
			return nil, err
		}
		a.Added = time.Unix(at, 0).Format(time.DateTime)
		s.entries[strings.ToLower(a.Alias)] = a
	}
	return s, rows.Err()
}

func (s *AliasStore) Lookup(name string) (ContactAlias, bool) {
	if s == nil {
		return ContactAlias{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.entries[strings.ToLower(strings.TrimSpace(name))]
	return a, ok
}

func (s *AliasStore) Set(a ContactAlias) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	a.Added = now.Format(time.DateTime)
	if s.db != nil {
		if _, err := s.db.Exec(`INSERT INTO contact_aliases (account, alias, chat, title, added_at) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT(account, alias) DO UPDATE SET chat = excluded.chat, title = excluded.title, added_at = excluded.added_at`,
			s.account, strings.ToLower(a.Alias), a.Chat, a.Title, now.Unix()); err != nil {
			return fmt.Errorf("save alias: %w", err)
		}
	}
	s.entries[strings.ToLower(a.Alias)] = a
	return nil
}

func (s *AliasStore) remove(alias string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := strings.ToLower(strings.TrimSpace(alias))
	if _, ok := s.entries[key]; !ok {
		return false, nil
	}
	if s.db != nil {
		if _, err := s.db.Exec(`DELETE FROM contact_aliases WHERE account = ? AND alias = ?`, s.account, key); err != nil {
			return false, fmt.Errorf("delete alias: %w", err)
		}
	}
	delete(s.entries, key)
	return true, nil
}

func (s *AliasStore) list() []ContactAlias {
	out := []ContactAlias{}
	if s == nil {
		return out
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.entries {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Alias) < strings.ToLower(out[j].Alias) })
	return out
}

func (c *Module) aliasesStore() *AliasStore {
	if c.aliases == nil {
		c.aliases, _ = newAliasStore(nil, "")
	}
	return c.aliases
}

// nolint:lll
type SetAliasArguments struct {
	Alias string `json:"alias" jsonschema:"required,description=Nickname (letters\\, digits\\, spaces\\, _ . -; up to 32 characters)"`
	User  string `json:"user" jsonschema:"required,description=User it stands for: name from tg_dialogs\\, @username\\, link or marked id"`
}

type AliasResponse struct {
	Done  bool         `json:"done"`
	Alias ContactAlias `json:"alias"`
	Note  string       `json:"note,omitempty"`
}

func (c *Module) SetContactAlias(args SetAliasArguments) (*mcp.ToolResponse, error) {
	alias := strings.TrimSpace(args.Alias)
	if !aliasPattern.MatchString(alias) {
		return nil, errors.New("alias: 1 to 32 letters, digits, spaces, _ . - (starting with a letter or digit)")
	}
	if reservedAlias(alias) {
		return nil, fmt.Errorf("%q cannot be an alias: it already means something else", alias)
	}
	store := c.aliasesStore()
	if a, ok := store.Lookup(alias); ok && strings.EqualFold(a.Chat, args.User) {
		return kernel.JSONResponse(AliasResponse{Done: true, Alias: a, Note: "already set"})
	}

	rsp := AliasResponse{}
	err := c.Do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		peer, err := c.ResolveTarget(ctx, api, args.User, kernel.TierWrite)
		if err != nil {
			return err
		}
		u, ok := peer.(*tg.InputPeerUser)
		if !ok {
			return errors.New("aliases are for users only")
		}
		p := kernel.Peer{Kind: kernel.PeerKindUser, ID: u.UserID, AccessHash: u.AccessHash}
		title := ""
		if cached, ok := c.Peers.Get(kernel.PeerKindUser, u.UserID); ok {
			title = cached.Title
		}
		// The usr[id:hash] form keeps working if the username changes.
		a := ContactAlias{Alias: alias, Chat: fmt.Sprintf("usr[%d:%d]", p.ID, p.AccessHash), Title: title}
		if err := store.Set(a); err != nil {
			return err
		}
		rsp = AliasResponse{Done: true, Alias: a}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to set alias: %w", err)
	}
	return kernel.JSONResponse(rsp)
}

type AliasArguments struct {
	Alias string `json:"alias" jsonschema:"required,description=Alias to delete (from tg_list_contact_aliases)"`
}

func (c *Module) DeleteContactAlias(args AliasArguments) (*mcp.ToolResponse, error) {
	removed, err := c.aliasesStore().remove(args.Alias)
	if err != nil {
		return nil, err
	}
	if !removed {
		return nil, fmt.Errorf("alias %q not found", args.Alias)
	}
	return kernel.JSONResponse(AliasResponse{Done: true, Alias: ContactAlias{Alias: args.Alias}})
}

type AliasListResponse struct {
	Results []ContactAlias `json:"results"`
}

func (c *Module) ListContactAliases(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	return kernel.JSONResponse(AliasListResponse{Results: c.aliases.list()})
}
