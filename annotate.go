package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/metoro-io/mcp-golang/transport"
)

// mcp-golang v0.8.0 cannot set tool annotations, and the official Go SDK
// needs Go 1.25 from v1.4.1 on. Until the module moves, this transport adds
// the annotations to every tools/list answer on its way out.

// toolAnnotations returns the MCP annotations of a tool of the given tier.
func toolAnnotations(name string, tier kernel.Tier) map[string]any {
	a := map[string]any{
		"title":         toolTitle(name),
		"readOnlyHint":  tier == kernel.TierRead,
		"openWorldHint": true, // every tool talks to Telegram or writes for it
	}
	if tier != kernel.TierRead {
		a["destructiveHint"] = tier == kernel.TierDestructive
	}
	return a
}

// toolTitle turns tg_send_message into "Send message".
func toolTitle(name string) string {
	s := strings.ReplaceAll(strings.TrimPrefix(name, "tg_"), "_", " ")
	if s == "" {
		return name
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

type annotatingTransport struct {
	transport.Transport
	annotations map[string]map[string]any

	mu      sync.Mutex
	pending map[transport.RequestId]bool
}

func newAnnotatingTransport(inner transport.Transport, tools []kernel.Tool) *annotatingTransport {
	ann := make(map[string]map[string]any, len(tools))
	for _, t := range tools {
		ann[t.Name] = toolAnnotations(t.Name, t.Tier)
	}
	return &annotatingTransport{Transport: inner, annotations: ann, pending: map[transport.RequestId]bool{}}
}

func (t *annotatingTransport) SetMessageHandler(handler func(ctx context.Context, message *transport.BaseJsonRpcMessage)) {
	t.Transport.SetMessageHandler(func(ctx context.Context, msg *transport.BaseJsonRpcMessage) {
		if msg != nil && msg.Type == transport.BaseMessageTypeJSONRPCRequestType && msg.JsonRpcRequest != nil && msg.JsonRpcRequest.Method == "tools/list" {
			t.mu.Lock()
			t.pending[msg.JsonRpcRequest.Id] = true
			t.mu.Unlock()
		}
		handler(ctx, msg)
	})
}

func (t *annotatingTransport) Send(ctx context.Context, msg *transport.BaseJsonRpcMessage) error {
	if msg != nil && msg.Type == transport.BaseMessageTypeJSONRPCResponseType && msg.JsonRpcResponse != nil {
		t.mu.Lock()
		isList := t.pending[msg.JsonRpcResponse.Id]
		delete(t.pending, msg.JsonRpcResponse.Id)
		t.mu.Unlock()
		if isList {
			if result, err := t.annotate(msg.JsonRpcResponse.Result); err == nil {
				copied := *msg.JsonRpcResponse
				copied.Result = result
				msg = &transport.BaseJsonRpcMessage{Type: msg.Type, JsonRpcResponse: &copied}
			}
		}
	}
	return t.Transport.Send(ctx, msg)
}

// annotate adds annotations to the tools of a tools/list result. Fields it
// does not know are kept as they are.
func (t *annotatingTransport) annotate(result json.RawMessage) (json.RawMessage, error) {
	var body map[string]json.RawMessage
	if err := json.Unmarshal(result, &body); err != nil {
		return nil, err
	}
	var tools []map[string]json.RawMessage
	if err := json.Unmarshal(body["tools"], &tools); err != nil {
		return nil, err
	}
	for _, tool := range tools {
		var name string
		if err := json.Unmarshal(tool["name"], &name); err != nil {
			continue
		}
		ann, ok := t.annotations[name]
		if !ok {
			continue
		}
		raw, err := json.Marshal(ann)
		if err != nil {
			return nil, err
		}
		tool["annotations"] = raw
	}
	raw, err := json.Marshal(tools)
	if err != nil {
		return nil, err
	}
	body["tools"] = raw
	return json.Marshal(body)
}
