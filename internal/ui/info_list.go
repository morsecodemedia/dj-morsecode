package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func AppendStatus(view, status string, width int) string {
	if status == "" {
		return view
	}
	if width <= 0 {
		width = 72
	}
	return view + "\n" + Center(Artist.Render(ansi.Truncate(status, width, "…")), width)
}

func RenderInfoList(title string, rows []string, width int, footer string) string {
	if width <= 0 {
		width = 72
	}
	lines := []string{Center(Header.Render(title), width), Divider(width)}
	for _, row := range rows {
		lines = append(lines, Artist.Render(ansi.Truncate(strings.Join(strings.Fields(row), " "), width, "…")))
	}
	lines = append(lines, Footer.Render(ansi.Truncate(footer, width, "…")))
	return strings.Join(lines, "\n")
}
