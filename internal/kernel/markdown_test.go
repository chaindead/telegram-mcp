package kernel

import (
	"testing"

	"github.com/gotd/td/tg"
)

func TestMarkdownToHTML(t *testing.T) {
	cases := []struct{ in, want string }{
		{"**bold** and __also__", "<b>bold</b> and <b>also</b>"},
		{"*it* and _it_", "<i>it</i> and <i>it</i>"},
		{"keep snake_case_name and 2*3*4", "keep snake_case_name and 2*3*4"},
		{"~~gone~~ ||secret||", "<s>gone</s> <tg-spoiler>secret</tg-spoiler>"},
		{"a < b & c > d", "a &lt; b &amp; c &gt; d"},
		{"`**not bold** <x>`", "<code>**not bold** &lt;x&gt;</code>"},
		{"[**Shop**](https://ex.com/a?b=1&c=2)", `<a href="https://ex.com/a?b=1&amp;c=2"><b>Shop</b></a>`},
		{"[bad](javascript:alert(1))", "[bad](javascript:alert(1))"},
		{`\*literal\* 1\.5`, "*literal* 1.5"},
		{"# Title\n- one\n* two", "<b>Title</b>\n• one\n• two"},
		{"> quoted **line**\n> second\nafter", "<blockquote>quoted <b>line</b>\nsecond</blockquote>\nafter"},
		{"```go\nx := a < b\n```\ndone", "<pre><code class=\"language-go\">x := a &lt; b</code></pre>\ndone"},
		{"_a_ _b_", "<i>a</i> <i>b</i>"},
	}
	for _, tc := range cases {
		if got := MarkdownToHTML(tc.in); got != tc.want {
			t.Errorf("%q:\n got %q\nwant %q", tc.in, got, tc.want)
		}
	}
}

func TestFormatTextMarkdown(t *testing.T) {
	c := &Client{}
	text, ents, err := c.FormatText("**Sale** today, [see](https://ex.com)", "markdown")
	if err != nil {
		t.Fatal(err)
	}
	if text != "Sale today, see" || len(ents) != 2 {
		t.Fatalf("%q %v", text, ents)
	}
	if _, ok := ents[0].(*tg.MessageEntityBold); !ok {
		t.Fatalf("bold: %#v", ents[0])
	}
}
