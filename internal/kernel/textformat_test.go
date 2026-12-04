package kernel

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestFormatText(t *testing.T) {
	c, _ := newMockClient(t)
	text, ents, err := c.FormatText(`<b>New</b> site for <a href="https://example.com">a salon</a>`, "html")
	if err != nil {
		t.Fatal(err)
	}
	if text != "New site for a salon" || len(ents) != 2 {
		t.Fatalf("%q %#v", text, ents)
	}
	if _, ok := ents[0].(*tg.MessageEntityBold); !ok {
		t.Fatalf("first entity %T", ents[0])
	}
	if u, ok := ents[1].(*tg.MessageEntityTextURL); !ok || u.URL != "https://example.com" {
		t.Fatalf("link %#v", ents[1])
	}

	if text, ents, _ := c.FormatText("<b>kept</b>", ""); text != "<b>kept</b>" || ents != nil {
		t.Fatal("plain must keep the text as is")
	}
	if _, _, err := c.FormatText("x", "markdown"); err == nil {
		t.Fatal("unknown format")
	}
	// A mention of a user without a known access hash stays plain text.
	if text, ents, err := c.FormatText(`<a href="tg://user?id=99">x</a>`, "html"); err != nil || text != "x" || len(ents) != 0 {
		t.Fatalf("unknown mention: %q %v %v", text, ents, err)
	}
	c.Peers.Put(Peer{Kind: PeerKindUser, ID: 99, AccessHash: 990})
	if _, ents, _ := c.FormatText(`<a href="tg://user?id=99">x</a>`, "html"); len(ents) != 1 {
		t.Fatalf("known mention: %v", ents)
	}
}
