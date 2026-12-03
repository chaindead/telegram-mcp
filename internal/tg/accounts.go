package tg

import (
	"context"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

type AccountInfo struct {
	Label    string `json:"label"`
	Default  bool   `json:"default,omitempty"`
	ID       int64  `json:"id,omitempty"`
	Name     string `json:"name,omitempty"`
	Username string `json:"username,omitempty"`
	Premium  bool   `json:"premium,omitempty"`
	Status   string `json:"status"`
}

type AccountsResponse struct {
	Results []AccountInfo `json:"results"`
	Note    string        `json:"note"`
}

// Label returns the account label of this client.
func (c *Client) Label() string {
	if c.accountLabel == "" {
		return DefaultAccount
	}
	return c.accountLabel
}

func (c *Client) accountInfo() (AccountInfo, error) {
	info := AccountInfo{Label: c.Label()}
	err := c.do(func(ctx context.Context, _ *telegram.Client, api *tg.Client) error {
		users, err := api.UsersGetUsers(ctx, []tg.InputUserClass{&tg.InputUserSelf{}})
		if err != nil {
			return err
		}
		for _, u := range users {
			self, ok := u.(*tg.User)
			if !ok {
				continue
			}
			status, _ := userStatus(self.Status)
			name := strings.TrimSpace(self.FirstName + " " + self.LastName)
			if name == "" {
				name = "Unknown"
			}
			info.ID, info.Name, info.Username, info.Premium, info.Status = self.ID, name, self.Username, self.Premium, status
		}
		return nil
	})
	return info, err
}

// ListAccounts lists the account of a single-account server.
func (c *Client) ListAccounts(_ EmptyArguments) (*mcp.ToolResponse, error) {
	info, err := c.accountInfo()
	if err != nil {
		return nil, err
	}
	info.Default = true
	return jsonResponse(AccountsResponse{
		Results: []AccountInfo{info},
		Note:    "Add more accounts with: telegram-mcp auth --account <label> (they share the SQLite session database).",
	})
}
