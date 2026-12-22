package ui

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"
)

func AppendStatus(view, status string, width int) string {
	if status == "" {
		return view
	}
	if width <= 0 {
		width = 72
	}
	return view + "\n" + Center(Artist.Render(ansi.Truncate(PlainLine(status), width, "…")), width)
}

func RenderInfoList(title string, rows []string, width int, footer string) string {
	if width <= 0 {
		width = 72
	}
	lines := []string{Center(Header.Render(ansi.Truncate(title, width, "…")), width), Divider(width)}
	for _, row := range rows {
		lines = append(lines, Artist.Render(ansi.Truncate(strings.Join(strings.Fields(PlainLine(row)), " "), width, "…")))
	}
	lines = append(lines, Footer.Render(ansi.Truncate(footer, width, "…")))
	return strings.Join(lines, "\n")
}

// PlainLine removes terminal control characters from display text.
func PlainLine(value string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, value)
}
