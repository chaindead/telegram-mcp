package tg

import (
	"context"
	"strings"

	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	mcp "github.com/metoro-io/mcp-golang"
)

// SetAccountLabel names the account this server runs as (TG_ACCOUNT_LABEL).
func (c *Client) SetAccountLabel(label string) {
	c.accountLabel = strings.TrimSpace(label)
}

type AccountInfo struct {
	Label    string `json:"label"`
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username,omitempty"`
	Premium  bool   `json:"premium,omitempty"`
	Status   string `json:"status"`
}

type AccountsResponse struct {
	Results []AccountInfo `json:"results"`
	Note    string        `json:"note"`
}

const accountsNote = "One server runs one account. To use several accounts, add one server entry per account, each with its own TG_SESSION_PATH and TG_ACCOUNT_LABEL."

// ListAccounts lists the accounts this server runs as (always one).
func (c *Client) ListAccounts(_ EmptyArguments) (*mcp.ToolResponse, error) {
	label := c.accountLabel
	if label == "" {
		label = "default"
	}
	rsp := AccountsResponse{Note: accountsNote}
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
			rsp.Results = append(rsp.Results, AccountInfo{
				Label:    label,
				ID:       self.ID,
				Name:     name,
				Username: self.Username,
				Premium:  self.Premium,
				Status:   status,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return jsonResponse(rsp)
}
