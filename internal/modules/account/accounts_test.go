package account

import (
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel"
	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestListAccounts(t *testing.T) {
	c, mock := newMockClient(t)
	c.AccountLabel = "business"
	mock.ExpectCall(&tg.UsersGetUsersRequest{ID: []tg.InputUserClass{&tg.InputUserSelf{}}}).
		ThenResult(&tg.UserClassVector{Elems: []tg.UserClass{&tg.User{ID: 77, Self: true, FirstName: "Ann", Username: "ann", Status: &tg.UserStatusRecently{}}}})

	rsp, err := c.ListAccounts(kernel.EmptyArguments{})
	if err != nil {
		t.Fatal(err)
	}
	got := kerneltest.Decode[AccountsResponse](t, rsp.Content[0].TextContent.Text)
	if len(got.Results) != 1 || got.Results[0].Label != "business" || got.Results[0].ID != 77 || got.Results[0].Name != "Ann" || got.Note == "" {
		t.Fatalf("%+v", got)
	}
}
