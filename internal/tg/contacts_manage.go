package tg

import (
	"context"
	"fmt"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// Destructive contact tools (phase 3.3). Each needs confirm=true and is
// hidden by default.

const maxContactsPerCall = 10

// resolveOtherUsers resolves names to users other than yourself.
func (c *Client) resolveOtherUsers(ctx context.Context, api *tg.Client, names []string) ([]tg.InputUserClass, []tg.InputPeerClass, error) {
	users := make([]tg.InputUserClass, 0, len(names))
	peers := make([]tg.InputPeerClass, 0, len(names))
	for _, n := range names {
		p, err := c.resolveTarget(ctx, api, n, TierDestructive)
		if err != nil {
			return nil, nil, fmt.Errorf("resolve %q: %w", n, err)
		}
		u, ok := inputUser(p)
		if _, self := p.(*tg.InputPeerSelf); !ok || self {
			return nil, nil, fmt.Errorf("%q is not another user", n)
		}
		users = append(users, u)
		peers = append(peers, p)
	}
	return users, peers, nil
}

// ---- tg_delete_contact ----

// nolint:lll
type DeleteContactArguments struct {
	Users []string `json:"users" jsonschema:"required,description=Contacts to delete (max 10): names from tg_dialogs\\, @usernames\\, aliases or marked ids. Chats with them stay"`
	Confirm
}

type ContactsChangeResponse struct {
	Done  bool     `json:"done"`
	Users []string `json:"users"`
	Note  string   `json:"note,omitempty"`
}

func (c *Client) DeleteContact(args DeleteContactArguments) (*mcp.ToolResponse, error) {
	if len(args.Users) == 0 || len(args.Users) > maxContactsPerCall {
		return nil, fmt.Errorf("users: give 1 to %d", maxContactsPerCall)
	}
	rsp := ContactsChangeResponse{Users: args.Users}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		users, _, err := c.resolveOtherUsers(ctx, api, args.Users)
		if err != nil {
			return err
		}
		if _, err := api.ContactsDeleteContacts(ctx, users); err != nil {
			return fmt.Errorf("delete contacts: %w", err)
		}
		c.contacts.reset()
		rsp.Done = true
		rsp.Note = "removed from your address book; chats and messages stay"
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to delete contacts: %w", err)
	}
	return jsonResponse(rsp)
}

// ---- tg_block_user / tg_unblock_user ----

// nolint:lll
type BlockArguments struct {
	User string `json:"user" jsonschema:"required,description=User or bot: name from tg_dialogs\\, @username\\, alias or marked id"`
	Confirm
}

func (c *Client) setBlocked(args BlockArguments, block bool) (*mcp.ToolResponse, error) {
	rsp := ContactsChangeResponse{Users: []string{args.User}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		_, peers, err := c.resolveOtherUsers(ctx, api, []string{args.User})
		if err != nil {
			return err
		}
		if block {
			_, err = api.ContactsBlock(ctx, &tg.ContactsBlockRequest{ID: peers[0]})
			rsp.Note = "they can no longer message or call you"
		} else {
			_, err = api.ContactsUnblock(ctx, &tg.ContactsUnblockRequest{ID: peers[0]})
		}
		if err != nil {
			return err
		}
		rsp.Done = true
		return nil
	})
	if err != nil {
		verb := "block"
		if !block {
			verb = "unblock"
		}
		return nil, fmt.Errorf("failed to %s: %w", verb, err)
	}
	return jsonResponse(rsp)
}

func (c *Client) BlockUser(args BlockArguments) (*mcp.ToolResponse, error) {
	return c.setBlocked(args, true)
}

func (c *Client) UnblockUser(args BlockArguments) (*mcp.ToolResponse, error) {
	return c.setBlocked(args, false)
}

// ---- tg_import_contacts ----

type ImportContact struct {
	Phone     string `json:"phone" jsonschema:"required,description=Phone number in international format (+380…)"`
	FirstName string `json:"first_name" jsonschema:"required,description=First name"`
	LastName  string `json:"last_name,omitempty" jsonschema:"description=Last name"`
}

// nolint:lll
type ImportContactsArguments struct {
	Contacts []ImportContact `json:"contacts" jsonschema:"required,description=Up to 10 people to add by phone number. Every number counts toward the daily phone lookup cap"`
	Confirm
}

type ImportContactsResponse struct {
	Added    []ContactInfo `json:"added"`
	NotFound []string      `json:"not_on_telegram,omitempty"`
	Note     string        `json:"note,omitempty"`
}

func (c *Client) ImportContacts(args ImportContactsArguments) (*mcp.ToolResponse, error) {
	if len(args.Contacts) == 0 || len(args.Contacts) > maxContactsPerCall {
		return nil, fmt.Errorf("contacts: give 1 to %d", maxContactsPerCall)
	}
	in := make([]tg.InputPhoneContact, len(args.Contacts))
	byClient := map[int64]string{}
	seen := map[string]bool{}
	for i, ct := range args.Contacts {
		phone, err := normalizePhone(ct.Phone)
		if err != nil {
			return nil, fmt.Errorf("contact %d: %w", i+1, err)
		}
		if seen[phone] {
			return nil, fmt.Errorf("contact %d: %s is listed twice", i+1, phone)
		}
		seen[phone] = true
		if strings.TrimSpace(ct.FirstName) == "" {
			return nil, fmt.Errorf("contact %d: first_name is empty", i+1)
		}
		id, err := randomID()
		if err != nil {
			return nil, err
		}
		in[i] = tg.InputPhoneContact{ClientID: id, Phone: phone, FirstName: strings.TrimSpace(ct.FirstName), LastName: strings.TrimSpace(ct.LastName)}
		byClient[id] = phone
	}

	rsp := ImportContactsResponse{Added: []ContactInfo{}}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		if err := c.phones.takeN(len(in)); err != nil {
			return err
		}
		res, err := api.ContactsImportContacts(ctx, in)
		if err != nil {
			return fmt.Errorf("import contacts: %w", err)
		}
		c.peers.Add(res.Users, nil)
		c.contacts.reset()
		users := newEntities(res.Users, nil).users
		found := map[int64]bool{}
		for _, imp := range res.Imported {
			found[imp.ClientID] = true
			if u, ok := users[imp.UserID]; ok {
				rsp.Added = append(rsp.Added, contactInfo(u, u.MutualContact))
			}
		}
		for _, ct := range in {
			if !found[ct.ClientID] {
				rsp.NotFound = append(rsp.NotFound, byClient[ct.ClientID])
			}
		}
		if len(res.RetryContacts) > 0 {
			rsp.Note = "Telegram asked to retry some numbers later: its import limit is reached for now"
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("failed to import contacts: %w", err)
	}
	return jsonResponse(rsp)
}
