package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// renderOpts controls how markdown is rendered to the terminal.
type renderOpts struct {
	width int  // wrap width; values <= 0 disable wrapping
	color bool // emit ANSI styling
}

const (
	ansiReset     = "\x1b[0m"
	ansiBold      = "\x1b[1m"
	ansiDim       = "\x1b[2m"
	ansiItalic    = "\x1b[3m"
	ansiUnderline = "\x1b[4m"
	ansiStrike    = "\x1b[9m"
	ansiFgGreen   = "\x1b[32m"
	ansiFgYellow  = "\x1b[33m"
	ansiFgBlue    = "\x1b[34m"
	ansiFgMagenta = "\x1b[35m"
	ansiFgCyan    = "\x1b[36m"
	ansiFgBrCyan  = "\x1b[96m"
	ansiFgBrBlue  = "\x1b[94m"
)

func render(w io.Writer, src []byte, opts renderOpts) error {
	bw := bufio.NewWriter(w)
	defer bw.Flush()

	r := &blockRenderer{w: bw, opts: opts}
	r.run(splitLines(src))
	return nil
}

func splitLines(src []byte) []string {
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	src = bytes.ReplaceAll(src, []byte("\r"), []byte("\n"))
	if len(src) == 0 {
		return nil
	}
	out := strings.Split(string(src), "\n")
	if len(out) > 0 && out[len(out)-1] == "" {
		out = out[:len(out)-1]
	}
	return out
}

type blockRenderer struct {
	w    *bufio.Writer
	opts renderOpts

	wroteAny bool
	atBlank  bool // last write left output positioned after a blank line
}

func (r *blockRenderer) run(lines []string) {
	for i := 0; i < len(lines); {
		line := lines[i]

		if strings.TrimSpace(line) == "" {
			r.writeBlank()
			i++
			continue
		}

		if isCodeFence(line) {
			lang, end := readFence(lines, i)
			r.writeCodeBlock(lines[i+1:end], lang)
			if end < len(lines) {
				i = end + 1
			} else {
				i = end
			}
			continue
		}

		if level, text := matchHeading(line); level > 0 {
			r.writeHeading(text, level)
			i++
			continue
		}

		if isHR(line) {
			r.writeHR()
			i++
			continue
		}

		if isBlockquote(line) {
			end := i
			var quote []string
			for end < len(lines) && isBlockquote(lines[end]) {
				quote = append(quote, stripBlockquote(lines[end]))
				end++
			}
			r.writeBlockquote(quote)
			i = end
			continue
		}

		if ok, _, _, _ := matchListItem(line); ok {
			i = r.writeList(lines, i)
			continue
		}

		if strings.HasPrefix(line, "    ") {
			end := i
			var code []string
			for end < len(lines) && (strings.HasPrefix(lines[end], "    ") || strings.TrimSpace(lines[end]) == "") {
				if strings.TrimSpace(lines[end]) == "" {
					code = append(code, "")
				} else {
					code = append(code, strings.TrimPrefix(lines[end], "    "))
				}
				end++
			}
			for len(code) > 0 && code[len(code)-1] == "" {
				code = code[:len(code)-1]
			}
			r.writeCodeBlock(code, "")
			i = end
			continue
		}

		// Paragraph: gather contiguous non-blank lines that don't start a new block.
		end := i
		var para []string
		for end < len(lines) && strings.TrimSpace(lines[end]) != "" && !startsBlock(lines[end]) {
			para = append(para, strings.TrimSpace(lines[end]))
			end++
		}
		r.writeParagraph(para)
		i = end
	}
}

func startsBlock(line string) bool {
	if isCodeFence(line) {
		return true
	}
	if level, _ := matchHeading(line); level > 0 {
		return true
	}
	if isHR(line) {
		return true
	}
	if isBlockquote(line) {
		return true
	}
	if ok, _, _, _ := matchListItem(line); ok {
		return true
	}
	return false
}

var hrRe = regexp.MustCompile(`^[ \t]*(?:\*[ \t]*\*[ \t]*\*[ \t*]*|-[ \t]*-[ \t]*-[ \t-]*|_[ \t]*_[ \t]*_[ \t_]*)[ \t]*$`)

func isHR(line string) bool {
	return hrRe.MatchString(line)
}

func isCodeFence(line string) bool {
	s := strings.TrimLeft(line, " ")
	return strings.HasPrefix(s, "```") || strings.HasPrefix(s, "~~~")
}

// readFence returns the fence's info-string and the index of the closing fence
// line. If no closing fence exists, end == len(lines).
func readFence(lines []string, start int) (string, int) {
	open := strings.TrimLeft(lines[start], " ")
	marker := "```"
	if strings.HasPrefix(open, "~~~") {
		marker = "~~~"
	}
	lang := strings.TrimSpace(strings.TrimLeft(open, "`~"))
	for j := start + 1; j < len(lines); j++ {
		s := strings.TrimLeft(lines[j], " ")
		if strings.HasPrefix(s, marker) {
			return lang, j
		}
	}
	return lang, len(lines)
}

// matchHeading returns the ATX heading level (1-6) and trimmed text, or
// level 0 when the line is not a heading.
func matchHeading(line string) (int, string) {
	s := strings.TrimLeft(line, " ")
	n := 0
	for n < len(s) && n < 6 && s[n] == '#' {
		n++
	}
	if n == 0 {
		return 0, ""
	}
	if n == len(s) {
		return n, ""
	}
	if s[n] != ' ' {
		return 0, ""
	}
	text := strings.TrimSpace(s[n+1:])
	text = strings.TrimRight(text, "# ")
	return n, text
}

func isBlockquote(line string) bool {
	s := strings.TrimLeft(line, " ")
	return strings.HasPrefix(s, ">")
}

func stripBlockquote(line string) string {
	s := strings.TrimLeft(line, " ")
	s = strings.TrimPrefix(s, ">")
	return strings.TrimPrefix(s, " ")
}

// matchListItem reports whether line starts a list item and returns its
// indent, marker (e.g. "-", "1."), and content.
func matchListItem(line string) (bool, int, string, string) {
	indent := 0
	for indent < len(line) && line[indent] == ' ' {
		indent++
	}
	rest := line[indent:]
	if len(rest) < 2 {
		return false, 0, "", ""
	}
	switch rest[0] {
	case '-', '*', '+':
		if rest[1] == ' ' {
			return true, indent, string(rest[0]), strings.TrimRight(rest[2:], " ")
		}
		return false, 0, "", ""
	}
	j := 0
	for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
		j++
	}
	if j == 0 || j > 9 || j+1 >= len(rest) {
		return false, 0, "", ""
	}
	if (rest[j] == '.' || rest[j] == ')') && rest[j+1] == ' ' {
		return true, indent, rest[:j+1], strings.TrimRight(rest[j+2:], " ")
	}
	return false, 0, "", ""
}

func (r *blockRenderer) writeBlank() {
	if !r.wroteAny || r.atBlank {
		return
	}
	r.w.WriteByte('\n')
	r.atBlank = true
}

// sep emits a blank line separator between blocks if one isn't already there.
func (r *blockRenderer) sep() {
	if !r.wroteAny || r.atBlank {
		return
	}
	r.w.WriteByte('\n')
	r.atBlank = true
}

func (r *blockRenderer) writeHeading(text string, level int) {
	if text == "" {
		return
	}
	r.sep()
	style := ""
	if r.opts.color {
		switch level {
		case 1:
			style = ansiBold + ansiFgBrCyan
		case 2:
			style = ansiBold + ansiFgCyan
		case 3:
			style = ansiBold + ansiFgBlue
		case 4:
			style = ansiBold + ansiFgMagenta
		default:
			style = ansiBold + ansiFgGreen
		}
	}
	runs := parseInline(text, r.opts.color)
	for i := range runs {
		runs[i].style = style + runs[i].style
	}
	out := wrap(runs, r.opts.width, "", "")
	fmt.Fprintln(r.w, out)
	r.wroteAny = true
	r.atBlank = false
}

func (r *blockRenderer) writeParagraph(lines []string) {
	if len(lines) == 0 {
		return
	}
	r.sep()
	text := strings.Join(lines, " ")
	runs := parseInline(text, r.opts.color)
	out := wrap(runs, r.opts.width, "", "")
	fmt.Fprintln(r.w, out)
	r.wroteAny = true
	r.atBlank = false
}

func (r *blockRenderer) writeCodeBlock(lines []string, lang string) {
	_ = lang
	r.sep()
	open, close := "", ""
	if r.opts.color {
		open, close = ansiDim, ansiReset
	}
	for _, line := range lines {
		r.w.WriteString("    ")
		r.w.WriteString(open)
		r.w.WriteString(line)
		r.w.WriteString(close)
		r.w.WriteByte('\n')
	}
	r.wroteAny = true
	r.atBlank = false
}

func (r *blockRenderer) writeHR() {
	r.sep()
	width := r.opts.width
	if width <= 0 || width > 100 {
		width = 60
	}
	if r.opts.color {
		r.w.WriteString(ansiDim)
	}
	r.w.WriteString(strings.Repeat("─", width))
	if r.opts.color {
		r.w.WriteString(ansiReset)
	}
	r.w.WriteByte('\n')
	r.wroteAny = true
	r.atBlank = false
}

func (r *blockRenderer) writeBlockquote(lines []string) {
	r.sep()
	text := strings.Join(lines, " ")
	runs := parseInline(text, r.opts.color)
	prefix := "> "
	if r.opts.color {
		prefix = ansiFgGreen + "│ " + ansiReset
	}
	out := wrap(runs, r.opts.width, prefix, prefix)
	fmt.Fprintln(r.w, out)
	r.wroteAny = true
	r.atBlank = false
}

func (r *blockRenderer) writeList(lines []string, start int) int {
	r.sep()
	bullets := []string{"•", "◦", "▪"}
	i := start
	for i < len(lines) {
		line := lines[i]
		if strings.TrimSpace(line) == "" {
			break
		}
		ok, indent, marker, content := matchListItem(line)
		if !ok {
			break
		}
		i++
		// Absorb continuation lines: any non-blank line indented at least to
		// the item's content column that doesn't itself start a new list item.
		contentCol := indent + len(marker) + 1
		for i < len(lines) {
			next := lines[i]
			if strings.TrimSpace(next) == "" {
				break
			}
			if nextOk, _, _, _ := matchListItem(next); nextOk {
				break
			}
			leading := 0
			for leading < len(next) && next[leading] == ' ' {
				leading++
			}
			if leading < contentCol {
				break
			}
			content += " " + strings.TrimSpace(next)
			i++
		}
		var bullet string
		if marker == "-" || marker == "*" || marker == "+" {
			depth := indent / 2
			bullet = bullets[depth%len(bullets)] + " "
		} else {
			bullet = marker + " "
		}
		visiblePrefix := strings.Repeat(" ", indent) + bullet
		styledPrefix := visiblePrefix
		if r.opts.color {
			styledPrefix = strings.Repeat(" ", indent) + ansiFgYellow + bullet + ansiReset
		}
		cont := strings.Repeat(" ", indent+visualLen(bullet))
		runs := parseInline(content, r.opts.color)
		out := wrap(runs, r.opts.width, styledPrefix, cont)
		fmt.Fprintln(r.w, out)
	}
	r.wroteAny = true
	r.atBlank = false
	return i
}
