package main

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

func validateBroadcastPublicTitle(title string) error {
	if title == "" {
		return nil
	}
	if strings.TrimSpace(title) != title || !utf8.ValidString(title) || utf8.RuneCountInString(title) > 120 || strings.ContainsFunc(title, unicode.IsControl) {
		return fmt.Errorf("public on-air title must be one line of up to 120 characters")
	}
	return nil
}

func broadcastTitleArgs(title string) []string {
	args := []string{"-map_metadata", "-1"}
	if title != "" {
		args = append(args, "-metadata:s:a:0", "TITLE="+title)
	}
	return args
}
