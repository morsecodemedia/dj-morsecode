package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

type agendaNotice struct {
	Start               time.Time
	Cancelled, Reminded bool
}

const agendaLeadFile = "agenda-reminders.json"

func agendaAlerts(args []string, out io.Writer, now time.Time) error {
	path, err := appConfigPath(agendaLeadFile)
	if err != nil {
		return err
	}
	if len(args) == 3 && args[0] == "set" {
		minutes, err := strconv.Atoi(args[2])
		if err != nil || minutes < 0 || minutes > 1440 || strings.TrimSpace(args[1]) == "" {
			return fmt.Errorf("use agenda-alerts set SERIES MINUTES with 0–1440 minutes")
		}
		return withStateLock(path, func() error {
			prefs, err := readOptionalJSON[map[string]int](path)
			if err != nil {
				return err
			}
			if prefs == nil {
				prefs = make(map[string]int)
			}
			if minutes == 0 {
				delete(prefs, args[1])
			} else {
				prefs[args[1]] = minutes
			}
			return saveStateJSON(path, prefs)
		})
	}
	if len(args) != 0 {
		return fmt.Errorf("use agenda-alerts or agenda-alerts set SERIES MINUTES")
	}
	lead, err := readOptionalJSON[map[string]int](path)
	if err != nil {
		return err
	}
	rows, _, err := collectShowAgenda(nil, now)
	if err != nil {
		return err
	}
	quietPath, err := appConfigPath("show-reminders.json")
	if err != nil {
		return err
	}
	settings, err := readOptionalJSON[reminderSettings](quietPath)
	if err != nil || settings.quietAt(now) {
		return err
	}
	checkpoint, err := appConfigPath("agenda-reminder-checkpoint.json")
	if err != nil {
		return err
	}
	return withStateLock(checkpoint, func() error {
		prior, err := readOptionalJSON[map[string]agendaNotice](checkpoint)
		if err != nil {
			return err
		}
		next := make(map[string]agendaNotice)
		for _, row := range rows {
			if lead[row.Series] <= 0 {
				continue
			}
			old, known := prior[row.ID]
			notice := agendaNotice{Start: row.Start, Cancelled: row.Cancelled, Reminded: old.Reminded}
			if known && (!old.Start.Equal(row.Start) || old.Cancelled != row.Cancelled) {
				status := "now starts " + row.Start.In(now.Location()).Format(time.RFC1123)
				if row.Cancelled {
					status = "was canceled"
				}
				fmt.Fprintf(out, "%q %s.\n", row.Title, status)
				notice.Reminded = false
			}
			if !notice.Reminded && !row.Cancelled && !row.Start.Before(now) && row.Start.Sub(now) <= time.Duration(lead[row.Series])*time.Minute {
				fmt.Fprintf(out, "%q starts at %s.\n", row.Title, row.Start.In(now.Location()).Format("15:04 MST"))
				notice.Reminded = true
			}
			next[row.ID] = notice
			if row.Kind == "broadcast" || row.Cancelled || !row.End.After(now) {
				continue
			}
			for _, airing := range rows {
				if airing.Kind == "broadcast" && !airing.Cancelled && airing.Start.Before(row.End) && row.Start.Before(airing.End) {
					fmt.Fprintf(out, "Conflict: %q overlaps broadcast %q.\n", row.Title, airing.Title)
				}
			}
		}
		return saveStateJSON(checkpoint, next)
	})
}
