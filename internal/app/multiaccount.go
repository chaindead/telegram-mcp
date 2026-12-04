package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/modules/account"
	mcp "github.com/metoro-io/mcp-golang"
)

// MultiAccountTools merges the tools of several accounts into one set. Each
// tool gets an `account` argument and runs on that account's modules, with
// that account's limits, lists and audit log.
//
// Read tools use the default account when `account` is empty. Write and
// destructive tools need it named, so nothing is ever sent from the wrong
// account by accident.
func MultiAccountTools(labels []string, accounts map[string]*Account, defaultAccount string) ([]kernel.Tool, error) {
	if len(labels) == 0 {
		return nil, errors.New("no accounts")
	}
	kernel.SetAccountHint(fmt.Sprintf("Account to act as: %s. Read tools use %s when empty; tools that change something need it named.",
		strings.Join(labels, ", "), defaultAccount))

	// The union of every account's tools, in first-seen order. A tool can
	// exist for one account only (sending on for one account, say).
	var order []string
	bases := map[string]kernel.Tool{}
	handlers := map[string]map[string]any{} // tool -> account -> handler
	for _, label := range labels {
		for _, t := range accounts[label].Tools() {
			if _, ok := bases[t.Name]; !ok {
				order = append(order, t.Name)
				bases[t.Name] = t
				handlers[t.Name] = map[string]any{}
			}
			handlers[t.Name][label] = t.Handler
		}
	}

	out := make([]kernel.Tool, 0, len(order))
	for _, name := range order {
		base := bases[name]
		tool := base
		if name == "tg_list_accounts" {
			tool.Description = "The accounts this server runs, with their labels. Pass a label as `account` to other tools"
			tool.Handler = func(kernel.EmptyArguments) (*mcp.ToolResponse, error) {
				return listAllAccounts(labels, accounts, defaultAccount)
			}
			out = append(out, tool)
			continue
		}
		if base.WithAccount == nil {
			return nil, fmt.Errorf("tool %s was not built with NewTool", name)
		}

		var only []string
		for _, l := range labels {
			if _, ok := handlers[name][l]; ok {
				only = append(only, l)
			}
		}
		if len(only) < len(labels) {
			tool.Description += fmt.Sprintf(" Only for account %s.", strings.Join(only, ", "))
		}

		tier, byLabel := base.Tier, handlers[name]
		tool.Handler = base.WithAccount(func(account string) (any, error) {
			label := strings.ToLower(strings.TrimSpace(account))
			if label == "" {
				if tier != kernel.TierRead {
					return nil, fmt.Errorf("name the account for this tool: account = one of %s", strings.Join(only, ", "))
				}
				label = defaultAccount
			}
			if accounts[label] == nil {
				return nil, fmt.Errorf("unknown account %q: use one of %s", label, strings.Join(labels, ", "))
			}
			h, ok := byLabel[label]
			if !ok {
				return nil, fmt.Errorf("%s is not available for account %s (only %s): check that account's settings", name, label, strings.Join(only, ", "))
			}
			return h, nil
		})
		out = append(out, tool)
	}
	return out, nil
}

func listAllAccounts(labels []string, accounts map[string]*Account, defaultAccount string) (*mcp.ToolResponse, error) {
	rsp := account.AccountsResponse{Results: []kernel.AccountInfo{}, Note: "Pass a label as `account`. Read tools default to " + defaultAccount + "; tools that change something need the account named."}
	for _, label := range labels {
		info, err := accounts[label].Kernel.AccountInfo()
		if err != nil {
			rsp.Results = append(rsp.Results, kernel.AccountInfo{Label: label, Status: "unavailable: " + err.Error()})
			continue
		}
		info.Default = label == defaultAccount
		rsp.Results = append(rsp.Results, info)
	}
	return kernel.JSONResponse(rsp)
}
