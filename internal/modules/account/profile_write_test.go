package account

import (
	"strings"
	"testing"

	"github.com/chaindead/telegram-mcp/internal/kernel/kerneltest"
	"github.com/gotd/td/tg"
)

func TestUpdateProfileValidates(t *testing.T) {
	c, mock := newMockClient(t)
	bad := []UpdateProfileArguments{
		{},
		{LastName: "X", ClearLast: true},
		{About: strings.Repeat("a", 141)},
		{FirstName: strings.Repeat("a", 65)},
	}
	for i, a := range bad {
		if _, err := c.UpdateProfile(a); err == nil {
			t.Errorf("case %d must fail before any request", i)
		}
	}
	req := &tg.AccountUpdateProfileRequest{}
	req.SetAbout("")
	mock.ExpectCall(req).ThenResult(&tg.User{ID: 1, Self: true, FirstName: "A"})
	if _, err := c.UpdateProfile(UpdateProfileArguments{ClearBio: true}); err != nil {
		t.Fatal(err)
	}
}

func TestPrivacyKeepsExceptions(t *testing.T) {
	c, mock := newMockClient(t)
	key := &tg.InputPrivacyKeyStatusTimestamp{}
	current := &tg.AccountPrivacyRules{
		Rules: []tg.PrivacyRuleClass{
			&tg.PrivacyValueAllowUsers{Users: []int64{7}},
			&tg.PrivacyValueDisallowChatParticipants{Chats: []int64{9}},
			&tg.PrivacyValueAllowAll{},
		},
		Users: []tg.UserClass{&tg.User{ID: 7, AccessHash: 70}},
	}
	mock.ExpectCall(&tg.AccountGetPrivacyRequest{Key: key}).ThenResult(current)
	mock.ExpectCall(&tg.AccountSetPrivacyRequest{Key: key, Rules: []tg.InputPrivacyRuleClass{
		&tg.InputPrivacyValueAllowUsers{Users: []tg.InputUserClass{&tg.InputUser{UserID: 7, AccessHash: 70}}},
		&tg.InputPrivacyValueDisallowChatParticipants{Chats: []int64{9}},
		&tg.InputPrivacyValueAllowContacts{},
		&tg.InputPrivacyValueDisallowAll{},
	}}).ThenResult(&tg.AccountPrivacyRules{Rules: []tg.PrivacyRuleClass{&tg.PrivacyValueAllowContacts{}, &tg.PrivacyValueDisallowAll{}}})

	rsp, err := c.SetPrivacySettings(SetPrivacyArguments{Key: "last_seen", Default: "contacts"})
	if err != nil {
		t.Fatal(err)
	}
	if got := kerneltest.Decode[PrivacySetting](t, rsp.Content[0].TextContent.Text); got.Default != "contacts" {
		t.Fatalf("%+v", got)
	}

	// replace_exceptions: no read, only the new rules.
	mock.ExpectCall(&tg.AccountSetPrivacyRequest{Key: key, Rules: []tg.InputPrivacyRuleClass{&tg.InputPrivacyValueDisallowAll{}}}).
		ThenResult(&tg.AccountPrivacyRules{Rules: []tg.PrivacyRuleClass{&tg.PrivacyValueDisallowAll{}}})
	if _, err := c.SetPrivacySettings(SetPrivacyArguments{Key: "last_seen", Default: "nobody", ReplaceExceptions: true}); err != nil {
		t.Fatal(err)
	}

	if _, err := c.SetPrivacySettings(SetPrivacyArguments{Key: "mood", Default: "nobody"}); err == nil {
		t.Fatal("unknown key must fail")
	}
	if _, err := c.SetPrivacySettings(SetPrivacyArguments{Key: "bio", Default: "friends"}); err == nil {
		t.Fatal("unknown default must fail")
	}
}

func TestDeleteProfilePhoto(t *testing.T) {
	c, mock := newMockClient(t)
	photos := &tg.PhotosPhotos{Photos: []tg.PhotoClass{
		&tg.Photo{ID: 11, AccessHash: 1, FileReference: []byte{1}},
		&tg.Photo{ID: 12, AccessHash: 2, FileReference: []byte{2}},
	}}
	mock.ExpectCall(&tg.PhotosGetUserPhotosRequest{UserID: &tg.InputUserSelf{}, Limit: 100}).ThenResult(photos)
	mock.ExpectCall(&tg.PhotosDeletePhotosRequest{ID: []tg.InputPhotoClass{&tg.InputPhoto{ID: 11, AccessHash: 1, FileReference: []byte{1}}}}).
		ThenResult(&tg.LongVector{Elems: []int64{11}})
	if _, err := c.DeleteProfilePhoto(DeleteProfilePhotoArguments{}); err != nil {
		t.Fatal(err)
	}

	mock.ExpectCall(&tg.PhotosGetUserPhotosRequest{UserID: &tg.InputUserSelf{}, Limit: 100}).ThenResult(photos)
	if _, err := c.DeleteProfilePhoto(DeleteProfilePhotoArguments{PhotoIDs: []string{"99"}}); err == nil {
		t.Fatal("an id that is not your photo must fail")
	}
}
