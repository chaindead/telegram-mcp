package kernel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/chaindead/telegram-mcp/internal/contracts"
	"github.com/chaindead/telegram-mcp/internal/platform/eventbus"
	mcp "github.com/metoro-io/mcp-golang"
)

// Tier says how much a tool can change.
type Tier int

const (
	// TierRead only reads.
	TierRead Tier = iota
	// TierWrite changes something reversible or low impact.
	TierWrite
	// TierDestructive is hard to undo or affects other people.
	TierDestructive
)

func (t Tier) String() string {
	switch t {
	case TierRead:
		return "read"
	case TierWrite:
		return "write"
	case TierDestructive:
		return "destructive"
	}
	return fmt.Sprintf("tier(%d)", int(t))
}

// Tool is one MCP tool with its tier. Handler is a func(Args) (*mcp.ToolResponse, error)
// ready for mcp.Server.RegisterTool.
type Tool struct {
	Name        string
	Description string
	Tier        Tier
	Handler     any

	// WithAccount builds a handler taking WithAccount[T] that runs the
	// handler route returns for the named account.
	WithAccount func(route func(account string) (any, error)) any
}

// Confirm is embedded in the arguments of destructive tools.
//
// nolint:lll
type Confirm struct {
	Confirm bool `json:"confirm,omitempty" jsonschema:"description=Must be true to run this destructive action. Set it only after the user explicitly asked for exactly this action"`
}

// Confirmed reports whether the caller confirmed the action.
func (c Confirm) Confirmed() bool { return c.Confirm }

type confirmer interface{ Confirmed() bool }

// ErrNotConfirmed is returned when a destructive tool is called without confirm=true.
var ErrNotConfirmed = errors.New("refused: destructive action needs confirm=true, set only after the user explicitly asked for it")

// NewTool wraps fn with the tier checks shared by every tool: destructive tools
// need confirm=true, and write/destructive calls are published as
// contracts.ToolInvoked (the audit module records them).
func NewTool[T any](c *Client, name, description string, tier Tier, fn func(T) (*mcp.ToolResponse, error)) Tool {
	if tier == TierDestructive {
		var zero T
		if _, ok := any(zero).(confirmer); !ok {
			panic(fmt.Sprintf("tool %s is destructive but %s does not embed tg.Confirm", name, reflect.TypeOf(zero)))
		}
		description += " Destructive: needs confirm=true."
	}

	handler := func(args T) (*mcp.ToolResponse, error) {
		var (
			rsp *mcp.ToolResponse
			err error
		)
		if cf, ok := any(args).(confirmer); tier == TierDestructive && (!ok || !cf.Confirmed()) {
			err = ErrNotConfirmed
		} else if tier != TierRead && c != nil {
			if err = c.CheckTopicScope(args); err == nil {
				rsp, err = fn(args)
			}
		} else {
			rsp, err = fn(args)
		}

		if tier != TierRead && c != nil {
			eventbus.Publish(context.Background(), c.Bus, contracts.ToolInvoked{
				Tool: name, Tier: tier.String(), Args: args, Err: err, At: time.Now(),
			})
		}
		return rsp, err
	}

	withAccount := func(route func(account string) (any, error)) any {
		return func(args WithAccount[T]) (*mcp.ToolResponse, error) {
			h, err := route(args.Account)
			if err != nil {
				return nil, err
			}
			return h.(func(T) (*mcp.ToolResponse, error))(args.Args)
		}
	}
	return Tool{Name: name, Description: description, Tier: tier, Handler: handler, WithAccount: withAccount}
}
