package tg

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/invopop/jsonschema"
	mcp "github.com/metoro-io/mcp-golang"
)

// WithAccount is the arguments of a tool plus `account`, in one flat JSON
// object: {"account": "business", "chat": "...", ...}.
type WithAccount[T any] struct {
	Account string
	Args    T
}

func (w *WithAccount[T]) UnmarshalJSON(data []byte) error {
	var head struct {
		Account string `json:"account"`
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	w.Account = head.Account
	if len(bytes.TrimSpace(data)) == 0 || string(bytes.TrimSpace(data)) == "null" {
		return nil
	}
	return json.Unmarshal(data, &w.Args)
}

var accountHint struct {
	mu   sync.Mutex
	text string
}

// schemaReflector matches the settings mcp-golang uses for tool schemas.
var schemaReflector = jsonschema.Reflector{
	Anonymous:                  true,
	AllowAdditionalProperties:  true,
	RequiredFromJSONSchemaTags: true,
	DoNotReference:             true,
	ExpandedStruct:             true,
}

// JSONSchema is the schema of T with an `account` property added.
func (WithAccount[T]) JSONSchema() *jsonschema.Schema {
	var zero T
	s := schemaReflector.Reflect(&zero)
	accountHint.mu.Lock()
	desc := accountHint.text
	accountHint.mu.Unlock()
	if s.Properties == nil {
		s.Properties = jsonschema.NewProperties()
	}
	s.Properties.Set("account", &jsonschema.Schema{Type: "string", Description: desc})
	s.Properties.MoveToFront("account")
	return s
}

// MultiAccountTools merges the tools of several accounts into one set. Each
// tool gets an `account` argument and runs on that account's client, with
// that account's limits, lists and audit log.
//
// Read tools use the default account when `account` is empty. Write and
// destructive tools need it named, so nothing is ever sent from the wrong
// account by accident.
func MultiAccountTools(labels []string, clients map[string]*Client, defaultAccount string) ([]Tool, error) {
	if len(labels) == 0 {
		return nil, errors.New("no accounts")
	}
	accountHint.mu.Lock()
	accountHint.text = fmt.Sprintf("Account to act as: %s. Read tools use %s when empty; tools that change something need it named.",
		strings.Join(labels, ", "), defaultAccount)
	accountHint.mu.Unlock()

	// The union of every account's tools, in first-seen order. A tool can
	// exist for one account only (sending on for one account, say).
	var order []string
	bases := map[string]Tool{}
	handlers := map[string]map[string]any{} // tool -> account -> handler
	for _, label := range labels {
		for _, t := range clients[label].Tools() {
			if _, ok := bases[t.Name]; !ok {
				order = append(order, t.Name)
				bases[t.Name] = t
				handlers[t.Name] = map[string]any{}
			}
			handlers[t.Name][label] = t.Handler
		}
	}

	out := make([]Tool, 0, len(order))
	for _, name := range order {
		base := bases[name]
		tool := base
		if name == "tg_list_accounts" {
			tool.Description = "The accounts this server runs, with their labels. Pass a label as `account` to other tools"
			tool.Handler = func(EmptyArguments) (*mcp.ToolResponse, error) {
				return listAllAccounts(labels, clients, defaultAccount)
			}
			out = append(out, tool)
			continue
		}
		if base.withAccount == nil {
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
		tool.Handler = base.withAccount(func(account string) (any, error) {
			label := strings.ToLower(strings.TrimSpace(account))
			if label == "" {
				if tier != TierRead {
					return nil, fmt.Errorf("name the account for this tool: account = one of %s", strings.Join(only, ", "))
				}
				label = defaultAccount
			}
			if clients[label] == nil {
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

func listAllAccounts(labels []string, clients map[string]*Client, defaultAccount string) (*mcp.ToolResponse, error) {
	rsp := AccountsResponse{Results: []AccountInfo{}, Note: "Pass a label as `account`. Read tools default to " + defaultAccount + "; tools that change something need the account named."}
	for _, label := range labels {
		info, err := clients[label].accountInfo()
		if err != nil {
			rsp.Results = append(rsp.Results, AccountInfo{Label: label, Status: "unavailable: " + err.Error()})
			continue
		}
		info.Default = label == defaultAccount
		rsp.Results = append(rsp.Results, info)
	}
	return jsonResponse(rsp)
}
