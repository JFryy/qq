package tui

import (
	"regexp"
	"strings"

	"charm.land/bubbles/v2/viewport"
	"charm.land/lipgloss/v2"
	"github.com/JFryy/qq/codec"
	"github.com/charmbracelet/x/ansi"
)

func highlightInPane(format codec.EncodingType) bool {
	return format == codec.JSON || format == codec.JSONL || format == codec.JSONC || format == codec.YAML
}

// Highlight visible lines before the viewport crops them horizontally. Unlike
// the CLI printer, the editor can use color even when stdout is redirected.
func dataStyle(pane *viewport.Model) func(int) lipgloss.Style {
	style := lipgloss.NewStyle().Transform(func(line string) string {
		// Minified JSON can put an entire file on one line. Keep two cells
		// of lookahead for the key separator at the edge of the pane.
		if len(line) > previewBytes {
			line = ansi.Truncate(line, pane.XOffset()+pane.Width()+2, "")
		}
		return highlightData(line)
	})
	return func(int) lipgloss.Style { return style }
}

// Match quoted values first so embedded colons and comment markers stay literal.
var (
	dataTokens  = regexp.MustCompile(`"(?:[^"\\]|\\.)*"?|'(?:[^']|'')*'?|#.*|//.*|[{}\[\],:]|[^\s{}\[\],:"']+(?::[^\s{}\[\],:"']+)*`)
	numberToken = regexp.MustCompile(`^[-+]?(?:0x[\da-fA-F]+|0o[0-7]+|(?:\d+\.?\d*|\.\d+)(?:[eE][-+]?\d+)?)$`)
)

func highlightData(line string) string {
	var b strings.Builder
	end := 0
	for _, match := range dataTokens.FindAllStringIndex(line, -1) {
		start, next := match[0], match[1]
		b.WriteString(line[end:start])
		token := line[start:next]
		rest := strings.TrimLeft(line[next:], " \t")
		style := resultStyle
		switch {
		case strings.HasPrefix(token, "#"), strings.HasPrefix(token, "//"):
			style = muted.Italic(true)
		case strings.HasPrefix(rest, ":"):
			style = sourceStyle
		case strings.EqualFold(token, "null") || token == "~":
			style = nullStyle
		case strings.EqualFold(token, "true") || strings.EqualFold(token, "false"):
			style = accent
		case numberToken.MatchString(token):
			style = warning
		case strings.IndexByte("{}[],:&*!", token[0]) >= 0, token == "-", token == "---", token == "...":
			style = helpStyle
		}
		b.WriteString(style.Render(token))
		end = next
	}
	b.WriteString(line[end:])
	return b.String()
}
