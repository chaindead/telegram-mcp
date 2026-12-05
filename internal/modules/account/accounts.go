package account

import (
	"github.com/chaindead/telegram-mcp/internal/kernel"
	mcp "github.com/metoro-io/mcp-golang"
)

type AccountsResponse struct {
	Results []kernel.AccountInfo `json:"results"`
	Note    string               `json:"note"`
}

// ListAccounts lists the account of a single-account server.
func (c *Module) ListAccounts(_ kernel.EmptyArguments) (*mcp.ToolResponse, error) {
	info, err := c.AccountInfo()
	if err != nil {
		return nil, err
	}
	info.Default = true
	return kernel.JSONResponse(AccountsResponse{
		Results: []kernel.AccountInfo{info},
		Note:    "Add more accounts with: telegram-mcp auth --account <label> (they share the SQLite session database).",
	})
}
