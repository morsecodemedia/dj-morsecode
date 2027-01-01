package main

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/youtube"
)

const agendaYouTubeFile = "show-agenda-youtube.json"

var agendaVideoID = regexp.MustCompile("^[A-Za-z0-9_-]{11}$")

type agendaYouTubeEvent struct {
	Title, Host string
	Start, End  time.Time
}

type agendaEntry struct {
	Followed                         bool
	ShowID, VideoStatus, StationName string
	BroadcastStatus                  string
	Series, Description, Link        string
	Presenter, Language, Topic       string
	OriginalStart                    time.Time
	Kind, Title, Source, ID          string
	Start, End                       time.Time
	CachedAt                         time.Time
	Cancelled                        bool
}

func agendaYouTubeID(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Port() != "" {
		return ""
	}
	id := ""
	ref, found := youtube.ParseURL(raw)
	if found && ref.Kind == youtube.ReferenceVideo {
		id = ref.VideoID
	} else if u.Hostname() == "www.youtube.com" || u.Hostname() == "youtube.com" || u.Hostname() == "m.youtube.com" {
		id, _ = strings.CutPrefix(u.Path, "/live/")
	}
	if !agendaVideoID.MatchString(id) {
		return ""
	}
	return id
}

func manageAgendaYouTube(args []string, in io.Reader, out io.Writer) error {
	path, err := appConfigPath(agendaYouTubeFile)
	if err != nil {
		return err
	}
	if len(args) == 2 && (args[0] == "open" || args[0] == "remove") {
		id := args[1]
		entries, err := readOptionalJSON[map[string]agendaYouTubeEvent](path)
		if err != nil {
			return err
		}
		prior, found := entries[id]
		if !found || !agendaVideoID.MatchString(id) {
			return fmt.Errorf("unknown saved YouTube event")
		}
		if args[0] == "open" {
			return openInBrowser("https://www.youtube.com/watch?v=" + id)
		}
		fmt.Fprintf(out, "Remove saved airing %q?\n", prior.Title)
		confirmed, err := confirmTransfer(in, out)
		if err != nil || !confirmed {
			return err
		}
		return withStateLock(path, func() error {
			latest, err := readOptionalJSON[map[string]agendaYouTubeEvent](path)
			if err != nil {
				return err
			}
			value, exists := latest[id]
			if !exists || !sameAgendaYouTubeEvent(prior, value) {
				return errStateChanged
			}
			delete(latest, id)
			return saveStateJSON(path, latest)
		})
	}
	if len(args) < 5 || len(args) > 6 || args[0] != "save" {
		return fmt.Errorf("use dj agenda-youtube save URL START END TITLE [HOST] or agenda-youtube open|remove VIDEO_ID")
	}
	id := agendaYouTubeID(args[1])
	start, startErr := time.Parse(time.RFC3339, args[2])
	end, endErr := time.Parse(time.RFC3339, args[3])
	title := strings.TrimSpace(args[4])
	host := ""
	if len(args) == 6 {
		host = strings.TrimSpace(args[5])
	}
	if id == "" || startErr != nil || endErr != nil || !end.After(start) || end.Sub(start) > 24*time.Hour ||
		title == "" || len([]rune(title)) > 150 || len([]rune(host)) > 100 {
		return fmt.Errorf("provide a YouTube video URL, start and end in RFC3339, and a short title")
	}
	entries, err := readOptionalJSON[map[string]agendaYouTubeEvent](path)
	if err != nil {
		return err
	}
	prior, existed := entries[id]
	if existed {
		fmt.Fprintf(out, "Replace %q on %s with %q on %s?\n", prior.Title, prior.Start.Format(time.RFC3339), title, start.Format(time.RFC3339))
		ok, err := confirmTransfer(in, out)
		if err != nil || !ok {
			return err
		}
	}
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[map[string]agendaYouTubeEvent](path)
		if err != nil {
			return err
		}
		latest, found := current[id]
		if found != existed || !sameAgendaYouTubeEvent(latest, prior) {
			return errStateChanged
		}
		if current == nil {
			current = make(map[string]agendaYouTubeEvent)
		}
		if !existed && len(current) >= 1000 {
			return fmt.Errorf("saved event limit reached")
		}
		current[id] = agendaYouTubeEvent{title, host, start, end}
		return saveStateJSON(path, current)
	})
}

func sameAgendaYouTubeEvent(a, b agendaYouTubeEvent) bool {
	return a.Title == b.Title && a.Host == b.Host && a.Start.Equal(b.Start) && a.End.Equal(b.End)
}

func readAgendaRadio(station radio.Station, start, end, now time.Time) (stationSchedule, error) {
	address := guideScheduleURL(station)
	if strings.HasPrefix(address, localSchedulePrefix) {
		path, err := scheduleCachePath(address, false)
		if err != nil {
			return stationSchedule{}, err
		}
		raw, err := readOptionalJSON[string](path + ".import")
		if err != nil {
			return stationSchedule{}, err
		}
		return importedCalendarScheduleRange(raw, start, end)
	}
	endpoint, err := remote.URL(address, nil)
	if err != nil {
		return stationSchedule{}, err
	}
	path, err := scheduleCachePath(endpoint.String(), true)
	if err != nil {
		return stationSchedule{}, err
	}
	cached, err := readOptionalJSON[cachedRadioSchedule](path)
	if err != nil {
		return stationSchedule{}, err
	}
	cached.Data.CachedAt = cached.Checked
	return applyScheduleExceptions(endpoint.String(), cached.Data, now), nil
}

func collectShowAgenda(args []string, now time.Time) ([]agendaEntry, int, error) {
	args, query, series, err := agendaFilters(args)
	if err != nil {
		return nil, 0, err
	}
	if len(args) > 3 {
		return nil, 0, fmt.Errorf("use show-agenda [DATE [day|week|month [radio|youtube|broadcast]]]")
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	if len(args) > 0 {
		parsed, err := time.ParseInLocation(time.DateOnly, args[0], now.Location())
		if err != nil {
			return nil, 0, fmt.Errorf("enter a date in YYYY-MM-DD format")
		}
		start = parsed
	}
	end := start.AddDate(0, 0, 7)
	if len(args) > 1 {
		switch args[1] {
		case "day":
			end = start.AddDate(0, 0, 1)
		case "week":
		case "month":
			start = time.Date(start.Year(), start.Month(), 1, 0, 0, 0, 0, start.Location())
			end = start.AddDate(0, 1, 0)
		default:
			return nil, 0, fmt.Errorf("choose day, week, or month")
		}
	}
	filter := ""
	if len(args) == 3 {
		filter = args[2]
		if filter != "radio" && filter != "youtube" && filter != "broadcast" {
			return nil, 0, fmt.Errorf("choose radio, youtube, or broadcast")
		}
	}
	var rows []agendaEntry
	unavailable := 0
	var seen = make(map[string]bool)
	overrides, err := readAgendaOverrides()
	if err != nil {
		return nil, 0, err
	}
	add := func(entry agendaEntry) {
		entry = applyAgendaOverride(entry, overrides)
		if entry.End.After(start) && entry.Start.Before(end) && !seen[entry.ID] &&
			(series == "" || strings.EqualFold(entry.Series, series)) && matchesAgenda(entry, query, now) {
			seen[entry.ID] = true
			rows = append(rows, entry)
		}
	}
	if filter == "" || filter == "radio" {
		catalog, err := radio.OpenUserCatalog()
		if err != nil {
			return nil, 0, err
		}
		followed, _ := readFollowedRadioShows()
		for _, station := range catalog.Stations() {
			if guideScheduleURL(station) == "" {
				continue
			}
			schedule, err := readAgendaRadio(station, start.AddDate(0, 0, -7), end.AddDate(0, 0, 7), now)
			if err != nil || (len(schedule.Programs) == 0 && schedule.CachedAt.IsZero()) {
				unavailable++
				continue
			}
			for _, program := range schedule.Programs {
				show := followedRadioShow{StationID: station.ID, ShowID: program.ShowID, Title: program.Title}
				id := icalUID(show, program)
				isFollowed := slices.ContainsFunc(followed, func(f followedRadioShow) bool {
					return f.StationID == station.ID && showMatches(f, program)
				})
				add(agendaEntry{Kind: "radio", Title: program.Title, Source: station.ID, StationName: station.Name, Series: station.ID + "/" + agendaSeriesName(program), Description: station.Name + " " + program.Description, Presenter: program.Presenter, Language: program.Language, Topic: program.Topic, Link: agendaStationLink(station.ID, station.Homepage), ID: id, ShowID: program.ShowID, Followed: isFollowed, OriginalStart: program.OriginalStart, Start: program.Start, End: program.End, CachedAt: schedule.CachedAt, Cancelled: program.Cancelled})
			}
		}
	}
	if filter == "" || filter == "youtube" {
		path, err := appConfigPath(agendaYouTubeFile)
		if err != nil {
			return nil, 0, err
		}
		events, err := readOptionalJSON[map[string]agendaYouTubeEvent](path)
		if err != nil {
			return nil, 0, err
		}
		metadata := readAgendaVideoCache()
		for id, e := range events {
			if agendaVideoID.MatchString(id) {
				add(projectAgendaVideo(id, e, metadata[id], now))
			}
		}
	}
	if filter == "" || filter == "broadcast" {
		path, err := appConfigPath(broadcastPlansFile)
		if err != nil {
			return nil, 0, err
		}
		plans, err := readOptionalJSON[map[string]broadcastPlan](path)
		if err != nil {
			return nil, 0, err
		}
		schedulePath, err := appConfigPath(broadcastScheduleFile)
		if err != nil {
			return nil, 0, err
		}
		schedule, err := readOptionalJSON[map[string]broadcastAiring](schedulePath)
		if err != nil {
			return nil, 0, err
		}
		for key, airing := range schedule {
			add(agendaEntry{Kind: "broadcast", Title: airing.Title, Source: airing.Plan,
				Series: airing.Plan, ID: "broadcast:" + key, Start: airing.Start, End: airing.End, BroadcastStatus: airing.Status, Cancelled: airing.Status == "canceled" || airing.Status == "rescheduled"})
		}
		for name, plan := range plans {
			key := broadcastAiringKey(broadcastAiring{Plan: name, Start: plan.Start})
			if _, armed := schedule[key]; !armed {
				add(agendaEntry{Kind: "broadcast", Title: plan.Title, Source: name, Series: name, ID: "broadcast:draft:" + name, Start: plan.Start, End: plan.End, BroadcastStatus: "draft"})
			}
		}
	}
	slices.SortFunc(rows, func(a, b agendaEntry) int {
		return cmp.Or(a.Start.Compare(b.Start), cmp.Compare(a.ID, b.ID))
	})
	return rows, unavailable, nil
}

func renderShowAgenda(args []string, out io.Writer, now time.Time) error {
	rows, unavailable, err := collectShowAgenda(args, now)
	if err != nil {
		return err
	}
	for _, row := range rows {
		status := ""
		switch {
		case row.Cancelled:
			status = " · cancelled"
		case row.Kind == "broadcast":
			status = " · " + row.BroadcastStatus
		case row.Kind == "youtube":
			status = " · " + row.VideoStatus
		case !row.CachedAt.IsZero():
			status = " · cached on " + row.CachedAt.In(now.Location()).Format(time.DateOnly)
		}
		fmt.Fprintf(out, "%s–%s · %s · %q · %q%s", row.Start.In(now.Location()).Format("Mon Jan 2 15:04 MST"), row.End.In(now.Location()).Format("15:04 MST"),
			row.Kind, row.Title, row.Source, status)
		if !row.OriginalStart.IsZero() && !row.Start.Equal(row.OriginalStart) {
			fmt.Fprintf(out, " · moved from %s", row.OriginalStart.In(now.Location()).Format("Mon Jan 2 15:04 MST"))
		}
		fmt.Fprintf(out, " · %s", row.ID)
		if row.Series != row.ID {
			fmt.Fprintf(out, " · series %q", row.Series)
		}
		fmt.Fprintln(out)
	}
	if len(rows) == 0 {
		fmt.Fprintln(out, "No saved or cached airings in this interval.")
	}
	if unavailable > 0 {
		fmt.Fprintf(out, "%d station schedules unavailable in the local cache. Refresh from the show guide or followed-show calendar.\n", unavailable)
	}
	return nil
}

func exportShowAgenda(args []string, now time.Time) error {
	if len(args) < 1 {
		return fmt.Errorf("use show-agenda-export FILE.ics [DATE [day|week|month [radio|youtube|broadcast]]]")
	}
	rows, _, err := collectShowAgenda(args[1:], now)
	if err != nil {
		return err
	}
	file, err := stateFile(args[0])
	if err != nil {
		return err
	}
	return finishStateExport(file, writeShowAgendaICalendar(file, rows, now))
}

func writeShowAgendaICalendar(out io.Writer, rows []agendaEntry, now time.Time) error {
	if _, err := io.WriteString(out, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//DJ MorseCode//Show Agenda//EN\r\nCALSCALE:GREGORIAN\r\n"); err != nil {
		return err
	}
	stamp := func(t time.Time) string { return t.UTC().Format("20060102T150405Z") }
	for _, entry := range rows {
		uid := fmt.Sprintf("%x@dj-morsecode", sha256.Sum256([]byte(entry.Kind+"\x00"+entry.ID)))
		lines := []string{
			"BEGIN:VEVENT", "UID:" + uid, "DTSTAMP:" + stamp(now), "DTSTART:" + stamp(entry.Start), "DTEND:" + stamp(entry.End),
			"SUMMARY:" + icalEscape(entry.Title), "CATEGORIES:" + entry.Kind,
		}
		switch {
		case entry.Cancelled:
			lines = append(lines, "STATUS:CANCELLED")
		case entry.Kind == "broadcast" && entry.BroadcastStatus == "scheduled":
			lines = append(lines, "STATUS:CONFIRMED")
		case entry.Kind == "broadcast" || entry.Kind == "youtube" || !entry.CachedAt.IsZero():
			lines = append(lines, "STATUS:TENTATIVE")
		}
		if entry.Link != "" {
			lines = append(lines, "URL:"+entry.Link)
		}
		if entry.Kind == "youtube" && agendaVideoID.MatchString(entry.ID) {
			lines = append(lines, "URL:https://www.youtube.com/watch?v="+entry.ID)
		}
		for _, line := range append(lines, "END:VEVENT") {
			if err := writeICalendarLine(out, line); err != nil {
				return err
			}
		}
	}
	_, err := io.WriteString(out, "END:VCALENDAR\r\n")
	return err
}
