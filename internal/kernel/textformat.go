package kernel

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gotd/td/telegram/message/entity"
	"github.com/gotd/td/telegram/message/html"
	"github.com/gotd/td/tg"
)

// FormatText turns text in the given format into plain text plus Telegram
// formatting entities. "html" accepts Telegram's HTML subset: <b>, <i>, <u>,
// <s>, <a href>, <code>, <pre>, <blockquote>, <tg-spoiler>. "markdown" is
// everyday Markdown (see MarkdownToHTML).
func (c *Client) FormatText(text, format string) (string, []tg.MessageEntityClass, error) {
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "", "plain":
		return text, nil, nil
	case "markdown", "md":
		return c.FormatText(MarkdownToHTML(text), "html")
	case "html":
		var b entity.Builder
		err := html.HTML(strings.NewReader(text), &b, html.Options{UserResolver: c.mentionResolver})
		if err != nil {
			return "", nil, fmt.Errorf("format html: %w", err)
		}
		plain, ents := b.Complete()
		return plain, ents, nil
	}
	return "", nil, unknownFormat(format)
}

// mentionResolver resolves tg://user?id= links from the peer cache, because
// a user account cannot mention someone without their access hash.
func (c *Client) mentionResolver(id int64) (tg.InputUserClass, error) {
	if c.Peers != nil {
		if p, ok := c.Peers.Get(PeerKindUser, id); ok {
			return &tg.InputUser{UserID: p.ID, AccessHash: p.AccessHash}, nil
		}
	}
	return nil, errors.New("mention of an unknown user: open a chat with them first, or use their @username")
}

func CheckLength(what, text string, max int) error {
	if n := utf8.RuneCountInString(text); n > max {
		return fmt.Errorf("%s is %d characters (without formatting); Telegram allows %d", what, n, max)
	}
	return nil
}
