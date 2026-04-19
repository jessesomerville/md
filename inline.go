package main

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// span is a piece of styled text produced by inline parsing. style holds the
// ANSI prefix (empty when color is off); the renderer appends ansiReset after
// emitting the text.
type span struct {
	style string
	text  string
}

type inlineState struct {
	bold, italic, strike bool
	color                bool
}

func (s inlineState) ansi() string {
	if !s.color {
		return ""
	}
	var b strings.Builder
	if s.bold {
		b.WriteString(ansiBold)
	}
	if s.italic {
		b.WriteString(ansiItalic)
	}
	if s.strike {
		b.WriteString(ansiStrike)
	}
	return b.String()
}

// parseInline turns a single block of inline markdown into styled spans.
// Recognized constructs: backslash escapes, `code spans`, **/__ bold,
// */_ italic, ~~strike~~, [text](url) links, ![alt](url) images.
func parseInline(src string, color bool) []span {
	return parseInlineWith(src, inlineState{color: color})
}

func parseInlineWith(src string, st inlineState) []span {
	var out []span
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, span{style: st.ansi(), text: buf.String()})
			buf.Reset()
		}
	}

	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == '\\' && i+1 < len(src):
			buf.WriteByte(src[i+1])
			i += 2

		case c == '`':
			end := strings.IndexByte(src[i+1:], '`')
			if end < 0 {
				buf.WriteByte(c)
				i++
				continue
			}
			flush()
			style := ""
			if st.color {
				style = ansiFgYellow
			}
			out = append(out, span{style: style, text: src[i+1 : i+1+end]})
			i = i + 2 + end

		case (c == '*' || c == '_') && i+1 < len(src) && src[i+1] == c:
			marker := src[i : i+2]
			end := strings.Index(src[i+2:], marker)
			if end < 0 {
				buf.WriteByte(c)
				i++
				continue
			}
			flush()
			inner := src[i+2 : i+2+end]
			next := st
			next.bold = true
			out = append(out, parseInlineWith(inner, next)...)
			i = i + 4 + end

		case c == '*' || c == '_':
			marker := string(c)
			end := strings.Index(src[i+1:], marker)
			if end < 0 {
				buf.WriteByte(c)
				i++
				continue
			}
			flush()
			inner := src[i+1 : i+1+end]
			next := st
			next.italic = true
			out = append(out, parseInlineWith(inner, next)...)
			i = i + 2 + end

		case c == '~' && i+1 < len(src) && src[i+1] == '~':
			end := strings.Index(src[i+2:], "~~")
			if end < 0 {
				buf.WriteByte(c)
				i++
				continue
			}
			flush()
			inner := src[i+2 : i+2+end]
			next := st
			next.strike = true
			out = append(out, parseInlineWith(inner, next)...)
			i = i + 4 + end

		case c == '!' && i+1 < len(src) && src[i+1] == '[':
			ok, alt, url, used := matchLink(src[i+1:])
			if !ok {
				buf.WriteByte(c)
				i++
				continue
			}
			flush()
			label := alt
			if label == "" {
				label = url
			}
			style := ""
			if st.color {
				style = ansiDim
			}
			out = append(out, span{style: style, text: "[image: " + label + "]"})
			i += 1 + used

		case c == '[':
			ok, text, url, used := matchLink(src[i:])
			if !ok {
				buf.WriteByte(c)
				i++
				continue
			}
			flush()
			linkStyle := ""
			urlStyle := ""
			if st.color {
				linkStyle = ansiFgBrBlue + ansiUnderline
				urlStyle = ansiDim
			}
			out = append(out, span{style: linkStyle, text: text})
			if url != "" && url != text {
				out = append(out, span{text: " ("})
				out = append(out, span{style: urlStyle, text: url})
				out = append(out, span{text: ")"})
			}
			i += used

		default:
			buf.WriteByte(c)
			i++
		}
	}
	flush()
	return out
}

// matchLink parses a link or image label of the form [text](url) starting at
// src[0]. It returns the inner text, the URL, and the number of bytes
// consumed (including the trailing ')').
func matchLink(src string) (bool, string, string, int) {
	if len(src) == 0 || src[0] != '[' {
		return false, "", "", 0
	}
	depth := 1
	i := 1
	for i < len(src) {
		if src[i] == '\\' && i+1 < len(src) {
			i += 2
			continue
		}
		if src[i] == '[' {
			depth++
		} else if src[i] == ']' {
			depth--
			if depth == 0 {
				break
			}
		}
		i++
	}
	if depth != 0 || i >= len(src) {
		return false, "", "", 0
	}
	text := src[1:i]
	if i+1 >= len(src) || src[i+1] != '(' {
		return false, "", "", 0
	}
	j := i + 2
	for j < len(src) && src[j] != ')' {
		if src[j] == '\\' && j+1 < len(src) {
			j += 2
			continue
		}
		j++
	}
	if j >= len(src) {
		return false, "", "", 0
	}
	return true, text, strings.TrimSpace(src[i+2 : j]), j + 1
}

var ansiRe = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// visualLen returns the on-screen rune count of s, ignoring ANSI escape
// sequences.
func visualLen(s string) int {
	if !strings.ContainsRune(s, '\x1b') {
		return utf8.RuneCountInString(s)
	}
	return utf8.RuneCountInString(ansiRe.ReplaceAllString(s, ""))
}

// wrapWord groups one or more styled segments that form a single non-breaking
// word (i.e. text containing no whitespace).
type wrapWord struct {
	parts []span
	width int // visible rune count
}

func toWords(spans []span) []wrapWord {
	var words []wrapWord
	var cur wrapWord
	flushCur := func() {
		if cur.width > 0 {
			words = append(words, cur)
			cur = wrapWord{}
		}
	}
	for _, s := range spans {
		i := 0
		for i < len(s.text) {
			j := i
			for j < len(s.text) && (s.text[j] == ' ' || s.text[j] == '\t') {
				j++
			}
			if j > i {
				flushCur()
				i = j
				continue
			}
			for j < len(s.text) && s.text[j] != ' ' && s.text[j] != '\t' {
				j++
			}
			seg := s.text[i:j]
			cur.parts = append(cur.parts, span{style: s.style, text: seg})
			cur.width += utf8.RuneCountInString(seg)
			i = j
		}
	}
	flushCur()
	return words
}

// wrap formats spans into one or more lines bounded by width. prefix is
// written at the start of the first line; cont is written at the start of
// each continuation line. width <= 0 disables wrapping entirely.
func wrap(spans []span, width int, prefix, cont string) string {
	emitWord := func(b *strings.Builder, w wrapWord) {
		for _, p := range w.parts {
			if p.style != "" {
				b.WriteString(p.style)
			}
			b.WriteString(p.text)
			if p.style != "" {
				b.WriteString(ansiReset)
			}
		}
	}

	if width <= 0 {
		var b strings.Builder
		b.WriteString(prefix)
		for _, s := range spans {
			if s.style != "" {
				b.WriteString(s.style)
			}
			b.WriteString(s.text)
			if s.style != "" {
				b.WriteString(ansiReset)
			}
		}
		return b.String()
	}

	words := toWords(spans)
	if len(words) == 0 {
		return ""
	}

	var lines []string
	var cur strings.Builder
	cur.WriteString(prefix)
	curLen := visualLen(prefix)
	first := true

	for _, w := range words {
		if first {
			emitWord(&cur, w)
			curLen += w.width
			first = false
			continue
		}
		if curLen+1+w.width > width {
			lines = append(lines, cur.String())
			cur.Reset()
			cur.WriteString(cont)
			curLen = visualLen(cont)
			emitWord(&cur, w)
			curLen += w.width
			continue
		}
		cur.WriteByte(' ')
		emitWord(&cur, w)
		curLen += 1 + w.width
	}
	lines = append(lines, cur.String())
	return strings.Join(lines, "\n")
}
