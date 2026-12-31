package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"slices"
	"time"
)

type publicBroadcastListing struct {
	Title  string    `json:"title"`
	Start  time.Time `json:"start"`
	End    time.Time `json:"end"`
	Status string    `json:"status"`
	Listen string    `json:"listen,omitempty"`
}

func writePublicBroadcastListing(args []string, out io.Writer, now time.Time) error {
	if len(args) > 1 {
		return fmt.Errorf("use broadcast-listing [PUBLIC_LISTEN_URL]")
	}
	var listen string
	if len(args) == 1 {
		u, err := url.Parse(args[0])
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
			return fmt.Errorf("provide a public HTTPS listening link without credentials, query, or fragment")
		}
		listen = u.String()
	}
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		return err
	}
	schedule, err := readOptionalJSON[map[string]broadcastAiring](path)
	if err != nil {
		return err
	}
	rows := make([]publicBroadcastListing, 0)
	for _, airing := range schedule {
		if !airing.End.After(now) || airing.Start.After(now.AddDate(0, 0, 31)) {
			continue
		}
		switch airing.Status {
		case "scheduled", "sending", "canceled":
		default:
			continue
		}
		row := publicBroadcastListing{Title: airing.Title, Start: airing.Start.UTC(), End: airing.End.UTC(), Status: airing.Status}
		if airing.Status != "canceled" {
			row.Listen = listen
		}
		rows = append(rows, row)
	}
	slices.SortFunc(rows, func(a, b publicBroadcastListing) int { return a.Start.Compare(b.Start) })
	return json.NewEncoder(out).Encode(rows)
}
