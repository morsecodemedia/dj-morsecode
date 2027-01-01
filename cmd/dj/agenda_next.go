package main

import (
	"fmt"
	"io"
	"time"
)

func showAgendaNext(args []string, out io.Writer, now time.Time) error {
	rows, _, err := collectShowAgenda(args, now)
	if err != nil {
		return err
	}
	foundUpcoming := false
	for _, row := range rows {
		if row.Cancelled || row.VideoStatus == "unavailable" || row.VideoStatus == "ended" || !row.End.After(now) && !calendarOnAir(row, now) {
			continue
		}
		if row.Start.After(now) {
			if foundUpcoming {
				break
			}
			foundUpcoming = true
			fmt.Fprintf(out, "Next · %s · %q · %s\n", row.Start.In(now.Location()).Format("Mon 15:04 MST"), row.Title, row.Kind)
			if row.Kind == "youtube" {
				fmt.Fprintf(out, "Open at airtime with dj agenda-youtube open %s\n", row.ID)
			}
		} else {
			fmt.Fprintf(out, "On now · %q · %s\n", row.Title, row.Kind)
		}
	}
	return nil
}
