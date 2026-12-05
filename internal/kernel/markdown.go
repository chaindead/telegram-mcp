package kernel

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
)

// MarkdownToHTML turns everyday Markdown, the way people and models write
// it, into Telegram's HTML subset. Telegram's own MarkdownV2 makes you
// escape every . - ! ( ), which is easy to get wrong; this does not.
//
//	**bold** __bold__   *italic* _italic_   ~~strike~~   ||spoiler||
//	`code`   ```lang\nblock\n```   [text](https://url)   > quote
//	# Heading (bold line)   - item / * item (• item)   \* a literal *
//
// Underscores inside words (snake_case) stay as they are. Telegram has no
// headings, tables or images; those stay plain text.
func MarkdownToHTML(md string) string {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var out []string
	var quote []string
	flushQuote := func() {
		if quote != nil {
			out = append(out, "<blockquote>"+strings.Join(quote, "\n")+"</blockquote>")
			quote = nil
		}
	}

	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if strings.HasPrefix(trimmed, "```") {
			flushQuote()
			lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			var code []string
			j := i + 1
			for ; j < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[j]), "```"); j++ {
				code = append(code, lines[j])
			}
			body := html.EscapeString(strings.Join(code, "\n"))
			if lang != "" && !strings.ContainsAny(lang, " \"<>&") {
				out = append(out, `<pre><code class="language-`+lang+`">`+body+`</code></pre>`)
			} else {
				out = append(out, "<pre>"+body+"</pre>")
			}
			i = j // the closing fence (or the end)
			continue
		}

		if strings.HasPrefix(trimmed, ">") {
			quote = append(quote, mdInline(strings.TrimSpace(strings.TrimPrefix(trimmed, ">"))))
			continue
		}
		flushQuote()

		if m := mdHeadingRe.FindStringSubmatch(line); m != nil {
			out = append(out, "<b>"+mdInline(strings.TrimSpace(m[1]))+"</b>")
			continue
		}
		if m := mdBulletRe.FindStringSubmatch(line); m != nil {
			out = append(out, m[1]+"• "+mdInline(m[2]))
			continue
		}
		out = append(out, mdInline(line))
	}
	flushQuote()
	return strings.Join(out, "\n")
}

var (
	mdHeadingRe = regexp.MustCompile(`^\s{0,3}#{1,6}\s+(.+?)\s*#*\s*$`)
	mdBulletRe  = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)

	mdEscapeRe = regexp.MustCompile("\\\\([\\\\`*_{}\\[\\]()#+\\-.!|~>])")
	mdCodeRe   = regexp.MustCompile("`([^`\n]+)`")
	mdLinkRe   = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\s]+)\)`)

	mdBoldRe      = regexp.MustCompile(`\*\*([^*\n]+?)\*\*`)
	mdBoldUnderRe = regexp.MustCompile(`(^|[^\pL\pN_])__([^_\n]+?)__($|[^\pL\pN_])`)
	mdStrikeRe    = regexp.MustCompile(`~~([^~\n]+?)~~`)
	mdSpoilerRe   = regexp.MustCompile(`\|\|([^|\n]+?)\|\|`)
	mdItalicRe    = regexp.MustCompile(`(^|[^\pL\pN*])\*([^*\s](?:[^*\n]*?[^*\s])?)\*`)
	mdItalicUnRe  = regexp.MustCompile(`(^|[^\pL\pN_])_([^_\s](?:[^_\n]*?[^_\s])?)_($|[^\pL\pN_])`)
)

// mdInline converts the inline Markdown of one line.
func mdInline(s string) string {
	var held []string
	hold := func(v string) string {
		held = append(held, v)
		return "\x00" + strconv.Itoa(len(held)-1) + "\x00"
	}

	// Escapes, code and links first, so nothing inside them is formatted.
	s = mdEscapeRe.ReplaceAllStringFunc(s, func(m string) string { return hold(html.EscapeString(m[1:])) })
	s = mdCodeRe.ReplaceAllStringFunc(s, func(m string) string {
		return hold("<code>" + html.EscapeString(m[1:len(m)-1]) + "</code>")
	})
	s = mdLinkRe.ReplaceAllStringFunc(s, func(m string) string {
		sub := mdLinkRe.FindStringSubmatch(m)
		url := sub[2]
		if !mdSafeURL(url) {
			return m
		}
		return hold(`<a href="` + html.EscapeString(url) + `">` + mdEmphasis(html.EscapeString(sub[1])) + `</a>`)
	})

	s = mdEmphasis(html.EscapeString(s))

	for i := len(held) - 1; i >= 0; i-- {
		s = strings.ReplaceAll(s, "\x00"+strconv.Itoa(i)+"\x00", held[i])
	}
	return s
}

func mdEmphasis(s string) string {
	s = mdBoldRe.ReplaceAllString(s, "<b>$1</b>")
	s = replaceAllRepeat(mdBoldUnderRe, s, "${1}<b>${2}</b>${3}")
	s = mdStrikeRe.ReplaceAllString(s, "<s>$1</s>")
	s = mdSpoilerRe.ReplaceAllString(s, "<tg-spoiler>$1</tg-spoiler>")
	s = mdItalicRe.ReplaceAllString(s, "${1}<i>${2}</i>")
	s = replaceAllRepeat(mdItalicUnRe, s, "${1}<i>${2}</i>${3}")
	return s
}

// replaceAllRepeat runs a replacement until nothing changes, for patterns
// that consume the character after a match (_a_ _b_).
func replaceAllRepeat(re *regexp.Regexp, s, repl string) string {
	for i := 0; i < 5; i++ {
		next := re.ReplaceAllString(s, repl)
		if next == s {
			break
		}
		s = next
	}
	return s
}

func mdSafeURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "tg://") || strings.HasPrefix(l, "mailto:")
}

// FormatNames lists the text formats the send tools accept.
const FormatNames = "plain, markdown or html"

func unknownFormat(format string) error {
	return fmt.Errorf("format %q: use %s", format, FormatNames)
}
