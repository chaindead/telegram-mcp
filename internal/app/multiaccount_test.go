package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/chaindead/telegram-mcp/internal/modules/account"
	"github.com/chaindead/telegram-mcp/internal/modules/contacts"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgmock"
	mcp "github.com/metoro-io/mcp-golang"
	"github.com/metoro-io/mcp-golang/transport/stdio"
)

func twoAccounts(t *testing.T) ([]string, map[string]*Account, map[string]*tgmock.Mock) {
	t.Helper()
	labels := []string{"business", "main"}
	accounts := map[string]*Account{}
	mocks := map[string]*tgmock.Mock{}
	for _, l := range labels {
		c, m := kerneltest.NewMockClient(t)
		c.AccountLabel = l
		a, err := NewAccount(c)
		if err != nil {
			t.Fatal(err)
		}
		accounts[l], mocks[l] = a, m
	}
	return labels, accounts, mocks
}

// callTool calls a merged tool with JSON arguments, as the MCP server does.
func callTool(t *testing.T, tool kernel.Tool, args string) (*mcp.ToolResponse, error) {
	t.Helper()
	fn := reflect.ValueOf(tool.Handler)
	in := reflect.New(fn.Type().In(0))
	if err := json.Unmarshal([]byte(args), in.Interface()); err != nil {
		t.Fatal(err)
	}
	out := fn.Call([]reflect.Value{in.Elem()})
	err, _ := out[1].Interface().(error)
	rsp, _ := out[0].Interface().(*mcp.ToolResponse)
	return rsp, err
}

func findTool(tools []kernel.Tool, name string) kernel.Tool {
	for _, t := range tools {
		if t.Name == name {
			return t
		}
	}
	return kernel.Tool{}
}

func TestMultiAccountRouting(t *testing.T) {
	labels, clients, _ := twoAccounts(t)
	tools, err := MultiAccountTools(labels, clients, "main")
	if err != nil {
		t.Fatal(err)
	}

	// Every tool can be registered with the MCP server (schema from the
	// generated argument type) and has the account argument.
	server := mcp.NewServer(stdio.NewStdioServerTransport())
	for _, tool := range tools {
		if err := server.RegisterTool(tool.Name, tool.Description, tool.Handler); err != nil {
			t.Fatalf("%s: %v", tool.Name, err)
		}
		if tool.Name == "tg_list_accounts" {
			continue
		}
		if _, ok := reflect.TypeOf(tool.Handler).In(0).FieldByName("Account"); !ok {
			t.Fatalf("%s has no account argument", tool.Name)
		}
	}

	// A write tool without account is refused before reaching any client.
	draft := findTool(tools, "tg_send")
	if _, err := callTool(t, draft, `{"name":"me","text":"hi"}`); err == nil || !strings.Contains(err.Error(), "name the account") {
		t.Fatalf("write without account: %v", err)
	}
	if _, err := callTool(t, draft, `{"account":"nobody","name":"me","text":"hi"}`); err == nil || !strings.Contains(err.Error(), "unknown account") {
		t.Fatalf("unknown account: %v", err)
	}

	// Destructive tools keep the confirm gate behind the account.
	del := findTool(tools, "tg_delete_messages")
	if _, err := callTool(t, del, `{"account":"main","chat":"me","message_ids":[1]}`); err != kernel.ErrNotConfirmed {
		t.Fatalf("confirm gate: %v", err)
	}
}

// Sending on for one account only: the tool exists once and refuses the
// other account.
func TestMultiAccountPerAccountSending(t *testing.T) {
	labels, clients, _ := twoAccounts(t)
	p := kernel.DefaultSendPolicy()
	p.Enabled, p.Allow = true, []string{"chn[9:99]"}
	clients["business"].Kernel.SetSendPolicy(p)

	tools, err := MultiAccountTools(labels, clients, "main")
	if err != nil {
		t.Fatal(err)
	}
	send := findTool(tools, "tg_send_message")
	if send.Name == "" || !strings.Contains(send.Description, "Only for account business") {
		t.Fatalf("send tool: %+v", send.Description)
	}
	if _, err := callTool(t, send, `{"account":"main","name":"chn[3:33]","text":"hi"}`); err == nil || !strings.Contains(err.Error(), "not available for account main") {
		t.Fatalf("main must not send: %v", err)
	}
	// Business reaches its own send checks (chat outside its allow list).
	if _, err := callTool(t, send, `{"account":"business","name":"chn[3:33]","text":"hi"}`); err == nil || !strings.Contains(err.Error(), "TG_SEND_ALLOW") {
		t.Fatalf("business send: %v", err)
	}
}

func TestMultiAccountReadDefaultsAndList(t *testing.T) {
	labels, clients, mocks := twoAccounts(t)
	tools, err := MultiAccountTools(labels, clients, "main")
	if err != nil {
		t.Fatal(err)
	}
	self := func(id int64, name string) *tg.UserClassVector {
		return &tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: id, Self: true, FirstName: name, Status: &tg.UserStatusRecently{}}}}
	}
	getSelf := &tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUserSelf{}}}

	// A read tool without account runs on the default account only (the
	// business mock has no expectation, so a call there would fail).
	if err := clients["main"].Contacts.Aliases().Set(contacts.ContactAlias{Alias: "boss", Chat: "usr[5:55]"}); err != nil {
		t.Fatal(err)
	}
	aliases := findTool(tools, "tg_list_contact_aliases")
	rsp, err := callTool(t, aliases, `{}`)
	if err != nil || !strings.Contains(rsp.Content[0].TextContent.Text, "boss") {
		t.Fatalf("default account: %v", err)
	}
	rsp, err = callTool(t, aliases, `{"account":"business"}`)
	if err != nil || strings.Contains(rsp.Content[0].TextContent.Text, "boss") {
		t.Fatalf("business must not see main's aliases: %v", err)
	}

	// tg_list_accounts asks every account.
	mocks["business"].ExpectCall(getSelf).ThenResult(self(2, "Biz"))
	mocks["main"].ExpectCall(getSelf).ThenResult(self(1, "Main"))
	rsp, err = callTool(t, findTool(tools, "tg_list_accounts"), `{}`)
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[account.AccountsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 2 || got.Results[0].Label != "business" || got.Results[0].ID != 2 || !got.Results[1].Default || got.Results[1].ID != 1 {
		t.Fatalf("%+v", got)
	}
}
