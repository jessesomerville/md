package main

import (
	"bytes"
	"strings"
	"testing"
)

func renderString(t *testing.T, src string, opts renderOpts) string {
	t.Helper()
	var buf bytes.Buffer
	if err := render(&buf, []byte(src), opts); err != nil {
		t.Fatalf("render(%q) returned error: %v", src, err)
	}
	return buf.String()
}

func TestRenderParagraph(t *testing.T) {
	got := renderString(t, "hello world", renderOpts{width: 80})
	want := "hello world\n"
	if got != want {
		t.Errorf("render(%q) = %q, want %q", "hello world", got, want)
	}
}

func TestRenderParagraphWraps(t *testing.T) {
	src := strings.TrimSpace(strings.Repeat("word ", 30))
	got := renderString(t, src, renderOpts{width: 30})
	for line := range strings.SplitSeq(strings.TrimRight(got, "\n"), "\n") {
		if visualLen(line) > 30 {
			t.Errorf("wrap(width=30) produced overlong line %q (visible len %d)", line, visualLen(line))
		}
	}
}

func TestRenderHeadingPlain(t *testing.T) {
	got := renderString(t, "# Hello", renderOpts{width: 80})
	want := "Hello\n"
	if got != want {
		t.Errorf("render(%q) = %q, want %q", "# Hello", got, want)
	}
}

func TestRenderHeadingColor(t *testing.T) {
	got := renderString(t, "## Hello", renderOpts{width: 80, color: true})
	if !strings.Contains(got, "Hello") {
		t.Errorf("render heading: text missing in %q", got)
	}
	if !strings.Contains(got, ansiBold) {
		t.Errorf("render heading: missing bold ANSI in %q", got)
	}
}

func TestRenderBoldItalic(t *testing.T) {
	got := renderString(t, "this is **bold** and *italic*", renderOpts{width: 80, color: true})
	if !strings.Contains(got, ansiBold) {
		t.Errorf("render(%q) missing bold ANSI in %q", "**bold**", got)
	}
	if !strings.Contains(got, ansiItalic) {
		t.Errorf("render(%q) missing italic ANSI in %q", "*italic*", got)
	}
	if strings.Contains(got, "**bold**") || strings.Contains(got, "*italic*") {
		t.Errorf("render leaked emphasis markers: %q", got)
	}
}

func TestRenderInlineCode(t *testing.T) {
	got := renderString(t, "use `fmt.Println` here", renderOpts{width: 80})
	if !strings.Contains(got, "fmt.Println") {
		t.Errorf("render inline code: text missing in %q", got)
	}
	if strings.Contains(got, "`fmt") {
		t.Errorf("render inline code: backticks leaked in %q", got)
	}
}

func TestRenderFencedCodeBlock(t *testing.T) {
	src := "```go\nfunc main() {}\n```"
	got := renderString(t, src, renderOpts{width: 80})
	if !strings.Contains(got, "    func main() {}") {
		t.Errorf("render code block: not indented in %q", got)
	}
	if strings.Contains(got, "```") {
		t.Errorf("render code block: fence leaked in %q", got)
	}
}

func TestRenderUnorderedList(t *testing.T) {
	src := "- one\n- two\n- three"
	got := renderString(t, src, renderOpts{width: 80})
	for _, want := range []string{"• one", "• two", "• three"} {
		if !strings.Contains(got, want) {
			t.Errorf("render unordered list: missing %q in %q", want, got)
		}
	}
}

func TestRenderOrderedList(t *testing.T) {
	src := "1. first\n2. second"
	got := renderString(t, src, renderOpts{width: 80})
	for _, want := range []string{"1. first", "2. second"} {
		if !strings.Contains(got, want) {
			t.Errorf("render ordered list: missing %q in %q", want, got)
		}
	}
}

func TestRenderBlockquote(t *testing.T) {
	got := renderString(t, "> a quote here", renderOpts{width: 80})
	if !strings.Contains(got, "> a quote here") {
		t.Errorf("render blockquote: got %q", got)
	}
}

func TestRenderHorizontalRule(t *testing.T) {
	got := renderString(t, "before\n\n---\n\nafter", renderOpts{width: 40})
	if !strings.Contains(got, strings.Repeat("─", 40)) {
		t.Errorf("render HR: missing or wrong width in %q", got)
	}
}

func TestRenderLink(t *testing.T) {
	got := renderString(t, "see [example](https://example.com) more", renderOpts{width: 80})
	if !strings.Contains(got, "example") {
		t.Errorf("render link: text missing in %q", got)
	}
	if !strings.Contains(got, "https://example.com") {
		t.Errorf("render link: url missing in %q", got)
	}
	if !strings.Contains(got, "example (https://example.com)") {
		t.Errorf("render link: expected text+url adjacency in %q", got)
	}
}

func TestRenderImage(t *testing.T) {
	got := renderString(t, "![alt text](pic.png)", renderOpts{width: 80})
	if !strings.Contains(got, "image:") || !strings.Contains(got, "alt text") {
		t.Errorf("render image: got %q", got)
	}
}

func TestRenderEscapes(t *testing.T) {
	got := renderString(t, `\*not italic\*`, renderOpts{width: 80})
	if !strings.Contains(got, "*not italic*") {
		t.Errorf("render escapes: got %q", got)
	}
}

func TestRenderParagraphSeparation(t *testing.T) {
	got := renderString(t, "first\n\nsecond", renderOpts{width: 80})
	want := "first\n\nsecond\n"
	if got != want {
		t.Errorf("render = %q, want %q", got, want)
	}
}

func TestRenderEmpty(t *testing.T) {
	got := renderString(t, "", renderOpts{width: 80})
	if got != "" {
		t.Errorf("render empty input: got %q, want empty", got)
	}
}

func TestRenderCollapsesBlankRuns(t *testing.T) {
	got := renderString(t, "first\n\n\n\nsecond", renderOpts{width: 80})
	want := "first\n\nsecond\n"
	if got != want {
		t.Errorf("render = %q, want %q (multiple blank lines should collapse)", got, want)
	}
}

func TestRenderNestedList(t *testing.T) {
	src := "- top\n  - nested"
	got := renderString(t, src, renderOpts{width: 80})
	if !strings.Contains(got, "• top") {
		t.Errorf("render nested list: missing top item in %q", got)
	}
	if !strings.Contains(got, "  ◦ nested") {
		t.Errorf("render nested list: expected nested bullet in %q", got)
	}
}

func TestRenderListItemContinuationLine(t *testing.T) {
	src := "- first item with a long\n  continuation line here\n- second"
	got := renderString(t, src, renderOpts{width: 80})
	if !strings.Contains(got, "• first item with a long continuation line here") {
		t.Errorf("render list continuation: expected merged item in %q", got)
	}
	if !strings.Contains(got, "• second") {
		t.Errorf("render list continuation: missing second item in %q", got)
	}
	if strings.Contains(got, "    continuation") {
		t.Errorf("render list continuation: continuation rendered as code block in %q", got)
	}
}

func TestRenderBoldKeepsOuterStyle(t *testing.T) {
	got := renderString(t, "## a **b** c", renderOpts{width: 80, color: true})
	if !strings.Contains(got, "a") || !strings.Contains(got, "b") || !strings.Contains(got, "c") {
		t.Errorf("render heading with bold: missing tokens in %q", got)
	}
	// Heading style must be present at multiple positions, since each emitted
	// run is wrapped in style+reset.
	if strings.Count(got, ansiBold) < 2 {
		t.Errorf("render heading with bold: expected bold ANSI to repeat across runs in %q", got)
	}
}
