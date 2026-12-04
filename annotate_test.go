package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/metoro-io/mcp-golang/transport"
)

type fakeTransport struct {
	transport.Transport
	handler func(context.Context, *transport.BaseJsonRpcMessage)
	sent    []*transport.BaseJsonRpcMessage
}

func (f *fakeTransport) SetMessageHandler(h func(context.Context, *transport.BaseJsonRpcMessage)) {
	f.handler = h
}

func (f *fakeTransport) Send(_ context.Context, m *transport.BaseJsonRpcMessage) error {
	f.sent = append(f.sent, m)
	return nil
}

func response(id int64, result string) *transport.BaseJsonRpcMessage {
	return &transport.BaseJsonRpcMessage{
		Type:            transport.BaseMessageTypeJSONRPCResponseType,
		JsonRpcResponse: &transport.BaseJSONRPCResponse{Id: transport.RequestId(id), Jsonrpc: "2.0", Result: json.RawMessage(result)},
	}
}

func TestAnnotatingTransport(t *testing.T) {
	inner := &fakeTransport{}
	at := newAnnotatingTransport(inner, []kernel.Tool{
		{Name: "tg_me", Tier: kernel.TierRead},
		{Name: "tg_send_message", Tier: kernel.TierWrite},
		{Name: "tg_delete_message", Tier: kernel.TierDestructive},
	})
	at.SetMessageHandler(func(context.Context, *transport.BaseJsonRpcMessage) {})
	inner.handler(context.Background(), &transport.BaseJsonRpcMessage{
		Type:           transport.BaseMessageTypeJSONRPCRequestType,
		JsonRpcRequest: &transport.BaseJSONRPCRequest{Id: 7, Method: "tools/list"},
	})

	list := `{"tools":[{"name":"tg_me","inputSchema":{"type":"object"}},{"name":"tg_send_message"},{"name":"tg_delete_message"},{"name":"other"}],"nextCursor":"abc"}`
	_ = at.Send(context.Background(), response(8, list)) // another request: untouched
	_ = at.Send(context.Background(), response(7, list))

	if string(inner.sent[0].JsonRpcResponse.Result) != list {
		t.Fatal("other responses must pass unchanged")
	}
	var got struct {
		Tools []struct {
			Name        string         `json:"name"`
			InputSchema map[string]any `json:"inputSchema"`
			Annotations map[string]any `json:"annotations"`
		} `json:"tools"`
		NextCursor string `json:"nextCursor"`
	}
	if err := json.Unmarshal(inner.sent[1].JsonRpcResponse.Result, &got); err != nil {
		t.Fatal(err)
	}
	if got.NextCursor != "abc" || got.Tools[0].InputSchema["type"] != "object" {
		t.Fatalf("other fields must be kept: %+v", got)
	}
	me, send, del, other := got.Tools[0].Annotations, got.Tools[1].Annotations, got.Tools[2].Annotations, got.Tools[3].Annotations
	if me["readOnlyHint"] != true || me["title"] != "Me" || me["destructiveHint"] != nil {
		t.Fatalf("read: %v", me)
	}
	if send["readOnlyHint"] != false || send["destructiveHint"] != false || send["title"] != "Send message" {
		t.Fatalf("write: %v", send)
	}
	if del["destructiveHint"] != true {
		t.Fatalf("destructive: %v", del)
	}
	if other != nil {
		t.Fatalf("unknown tool: %v", other)
	}
}
