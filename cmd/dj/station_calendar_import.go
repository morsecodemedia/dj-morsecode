package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
	"github.com/morsecodemedia/dj-morsecode/internal/ui"
)

const localSchedulePrefix = "local-schedule:"

type importedCalendarEvent struct {
	title, uid, rule, description string
	presenter, language, topic    string
	start, end, recurrence        time.Time
	excluded                      []time.Time
	cancelled                     bool
}

func calendarStamp(key, value string) (time.Time, error) {
	if strings.HasSuffix(value, "Z") {
		return time.Parse("20060102T150405Z", value)
	}
	loc := time.Local
	for _, parameter := range strings.Split(key, ";")[1:] {
		if zone, ok := strings.CutPrefix(parameter, "TZID="); ok {
			var err error
			loc, err = time.LoadLocation(strings.Trim(zone, "\""))
			if err != nil {
				return time.Time{}, err
			}
		}
	}
	at, err := time.ParseInLocation("20060102T150405", value, loc)
	if err == nil && at.Format("20060102T150405") != value {
		return time.Time{}, fmt.Errorf("calendar time does not exist in its timezone")
	}
	return at, err
}

func parseImportedCalendar(raw string) ([]importedCalendarEvent, error) {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	raw = strings.NewReplacer("\n ", "", "\n\t", "").Replace(raw)
	titles := strings.NewReplacer(`\,`, ",", `\;`, ";", `\n`, " ", `\N`, " ", `\\`, `\`)
	var events []importedCalendarEvent
	var event *importedCalendarEvent
	calendar := false
	for _, line := range strings.Split(raw, "\n") {
		switch line {
		case "BEGIN:VCALENDAR":
			calendar = true
		case "BEGIN:VEVENT":
			if event != nil {
				return nil, fmt.Errorf("nested calendar event")
			}
			event = &importedCalendarEvent{}
		case "END:VEVENT":
			if event == nil || event.uid == "" || (!event.cancelled || event.recurrence.IsZero()) && (event.title == "" || event.start.IsZero() || !event.end.After(event.start)) {
				return nil, fmt.Errorf("calendar event needs UID, SUMMARY, DTSTART and DTEND")
			}
			events = append(events, *event)
			if len(events) > 2000 {
				return nil, fmt.Errorf("calendar exceeds 2000 events")
			}
			event = nil
		default:
			if event == nil {
				continue
			}
			key, value, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			field, _, _ := strings.Cut(key, ";")
			var err error
			switch field {
			case "SUMMARY":
				event.title = ui.PlainLine(titles.Replace(value))
			case "DESCRIPTION":
				event.description = ui.PlainLine(titles.Replace(value))
			case "CATEGORIES":
				event.topic = ui.PlainLine(titles.Replace(value))
			case "X-PRESENTER":
				event.presenter = ui.PlainLine(titles.Replace(value))
			case "X-LANGUAGE":
				event.language = ui.PlainLine(titles.Replace(value))
			case "UID":
				event.uid = ui.PlainLine(value)
			case "STATUS":
				event.cancelled = value == "CANCELLED"
			case "RRULE":
				event.rule = value
			case "DTSTART":
				event.start, err = calendarStamp(key, value)
			case "DTEND":
				event.end, err = calendarStamp(key, value)
			case "RECURRENCE-ID":
				event.recurrence, err = calendarStamp(key, value)
			case "EXDATE":
				for _, date := range strings.Split(value, ",") {
					at, err := calendarStamp(key, date)
					if err != nil {
						return nil, err
					}
					event.excluded = append(event.excluded, at)
				}
			}
			if err != nil {
				return nil, fmt.Errorf("calendar %s: %w", field, err)
			}
		}
	}
	if !calendar || event != nil || len(events) == 0 {
		return nil, fmt.Errorf("no complete events in calendar")
	}
	return events, nil
}

func importedCalendarSchedule(raw string, now time.Time) (stationSchedule, error) {
	return importedCalendarScheduleRange(raw, now, now.AddDate(0, 0, 8))
}

func importedCalendarScheduleRange(raw string, startAt, endAt time.Time) (stationSchedule, error) {
	events, err := parseImportedCalendar(raw)
	if err != nil {
		return stationSchedule{}, err
	}
	result := stationSchedule{Publisher: "Imported local calendar"}
	type eventKey struct {
		uid string
		at  int64
	}
	overrides := make(map[eventKey]importedCalendarEvent)
	for _, e := range events {
		if !e.recurrence.IsZero() {
			overrides[eventKey{e.uid, e.recurrence.Unix()}] = e
		}
	}
	add := func(e importedCalendarEvent, start, end, occurrence time.Time) {
		if !end.After(startAt) || !start.Before(endAt) {
			return
		}
		id := e.uid
		if !occurrence.IsZero() {
			id += "\x00" + occurrence.UTC().Format(time.RFC3339)
		}
		result.Programs = append(result.Programs, radioProgram{Title: e.title, Description: e.description, Presenter: e.presenter, Language: e.language, Topic: e.topic, ShowID: e.uid,
			AiringID: id, OriginalStart: occurrence, Start: start, End: end, Cancelled: e.cancelled, PublisherDated: e.rule == ""})
	}
	for _, e := range events {
		if !e.recurrence.IsZero() {
			continue
		}
		if e.rule == "" {
			if !slices.ContainsFunc(e.excluded, func(at time.Time) bool { return at.Equal(e.start) }) {
				if override, ok := overrides[eventKey{e.uid, e.start.Unix()}]; !ok {
					add(e, e.start, e.end, time.Time{})
				} else if override.cancelled {
					e.cancelled = true
					add(e, e.start, e.end, time.Time{})
				}
			}
			continue
		}
		interval, count := 1, 0
		var until time.Time
		var days []time.Weekday
		weekly := false
		for _, option := range strings.Split(e.rule, ";") {
			key, value, _ := strings.Cut(option, "=")
			switch key {
			case "FREQ":
				weekly = value == "WEEKLY"
			case "INTERVAL":
				interval, err = strconv.Atoi(value)
			case "COUNT":
				count, err = strconv.Atoi(value)
			case "UNTIL":
				until, err = calendarStamp("DTSTART;TZID="+e.start.Location().String(), value)
			case "BYDAY":
				for _, day := range strings.Split(value, ",") {
					d, ok := map[string]time.Weekday{"SU": 0, "MO": 1, "TU": 2, "WE": 3, "TH": 4, "FR": 5, "SA": 6}[day]
					if !ok {
						return stationSchedule{}, fmt.Errorf("invalid BYDAY value")
					}
					days = append(days, d)
				}
			case "WKST":
				if value != "MO" {
					return stationSchedule{}, fmt.Errorf("weekly iCalendar import uses Monday week starts")
				}
			default:
				return stationSchedule{}, fmt.Errorf("unsupported recurrence option %s", key)
			}
			if err != nil {
				return stationSchedule{}, err
			}
		}
		if !weekly || interval < 1 || interval > 52 || count < 0 {
			return stationSchedule{}, fmt.Errorf("use a weekly recurrence with a positive interval")
		}
		if len(days) == 0 {
			days = []time.Weekday{e.start.Weekday()}
		}
		loc := e.start.Location()
		first := time.Date(e.start.Year(), e.start.Month(), e.start.Day(), 12, 0, 0, 0, loc)
		weekdayOffset := (int(first.Weekday()) + 6) % 7
		duration := e.end.Sub(e.start)
		var seen int
		startDay := 0
		if count == 0 {
			startDay = max(0, int(startAt.Sub(first).Hours()/24)-8)
		}
		for i := startDay; i <= 36525; i++ {
			day := first.AddDate(0, 0, i)
			if day.After(endAt.AddDate(0, 0, 1)) {
				break
			}
			if (i+weekdayOffset)/7%interval != 0 || !slices.Contains(days, day.Weekday()) {
				continue
			}
			at := time.Date(day.Year(), day.Month(), day.Day(), e.start.Hour(), e.start.Minute(), e.start.Second(), 0, loc)
			if at.Hour() != e.start.Hour() || at.Minute() != e.start.Minute() {
				continue
			}
			if !until.IsZero() && at.After(until) {
				break
			}
			seen++
			if count > 0 && seen > count {
				break
			}
			if replacement, ok := overrides[eventKey{e.uid, at.Unix()}]; ok {
				if replacement.cancelled {
					eCopy := e
					eCopy.cancelled = true
					add(eCopy, at, at.Add(duration), at)
				}
				continue
			}
			if !slices.ContainsFunc(e.excluded, func(excluded time.Time) bool { return excluded.Equal(at) }) {
				add(e, at, at.Add(duration), at)
			}
		}
	}
	for _, e := range overrides {
		if !e.cancelled {
			occurrence := e.recurrence
			if slices.ContainsFunc(events, func(base importedCalendarEvent) bool {
				return base.uid == e.uid && base.recurrence.IsZero() && base.rule == ""
			}) {
				occurrence = time.Time{}
			}
			add(e, e.start, e.end, occurrence)
		}
	}
	slices.SortFunc(result.Programs, func(a, b radioProgram) int {
		if cmp := a.Start.Compare(b.Start); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ShowID, b.ShowID)
	})
	return result, nil
}

func importStationCalendar(id, filename string, in io.Reader, out io.Writer) error {
	catalog, err := radio.OpenUserCatalog()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(catalog.Stations(), func(s radio.Station) bool { return s.ID == id }) {
		return fmt.Errorf("unknown station ID %q", id)
	}
	info, err := os.Stat(filename)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("choose a regular local calendar file")
	}
	input, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer input.Close()
	data, err := remote.ReadLimit(input, 256<<10)
	if err != nil {
		return err
	}
	schedule, err := importedCalendarSchedule(string(data), time.Now())
	if err != nil {
		return err
	}
	address := localSchedulePrefix + id
	path, err := scheduleCachePath(address, false)
	if err != nil {
		return err
	}
	path += ".import"
	before, err := readOptionalJSON[string](path)
	if err != nil {
		return err
	}
	if before != "" {
		now := time.Now()
		old, err := importedCalendarSchedule(before, now)
		if err != nil {
			return fmt.Errorf("read existing calendar: %w", err)
		}
		same := func(a, b radioProgram) bool {
			return a.ShowID == b.ShowID && a.Title == b.Title && a.Start.Equal(b.Start) && a.End.Equal(b.End) && a.Cancelled == b.Cancelled
		}
		for _, row := range old.Programs {
			if !slices.ContainsFunc(schedule.Programs, func(next radioProgram) bool { return same(row, next) }) {
				fmt.Fprintf(out, "Remove or change · %s · %s\n", row.Start.Format(time.RFC3339), row.Title)
			}
		}
		for _, row := range schedule.Programs {
			if !slices.ContainsFunc(old.Programs, func(previous radioProgram) bool { return same(row, previous) }) {
				fmt.Fprintf(out, "Add or change · %s · %s\n", row.Start.Format(time.RFC3339), row.Title)
			}
		}
	}
	fmt.Fprintf(out, "%s · %d airings over the next eight days\n", id, len(schedule.Programs))
	for _, show := range schedule.Programs[:min(20, len(schedule.Programs))] {
		fmt.Fprintf(out, "%s · %s\n", show.Start.Format(time.RFC3339), show.Title)
	}
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := readOptionalJSON[string](path)
		if err != nil {
			return err
		}
		if latest != before {
			return errStateChanged
		}
		return saveStateJSON(path, string(data))
	})
}

func localStationSchedule(stationID string) string {
	address := localSchedulePrefix + stationID
	path, err := scheduleCachePath(address, false)
	if err == nil {
		if stored, e := readOptionalJSON[string](path + ".import"); e == nil && stored != "" {
			return address
		}
	}
	return ""
}

func retireStationCalendar(id string, in io.Reader, out io.Writer) error {
	path, err := scheduleCachePath(localSchedulePrefix+id, false)
	if err != nil {
		return err
	}
	path += ".import"
	old, err := readOptionalJSON[string](path)
	if err != nil {
		return err
	}
	if old == "" {
		return fmt.Errorf("this station has no imported calendar")
	}
	fmt.Fprintf(out, "Retire the local calendar for %q and use the publisher schedule where available?\n", id)
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		current, err := readOptionalJSON[string](path)
		if err != nil {
			return err
		}
		if current != old {
			return errStateChanged
		}
		return os.Remove(path)
	})
}
