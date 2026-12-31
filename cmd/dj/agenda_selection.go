package main

import (
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func agendaSeriesName(p radioProgram) string {
	if p.ShowID != "" {
		return p.ShowID
	}
	return p.Title
}

func agendaStationLink(id, homepage string) string {
	if homepage == radio.BuiltInHomepage(id) {
		return agendaPublicLink(homepage)
	}
	return ""
}

func agendaPublicLink(address string) string {
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.User != nil || u.Hostname() == "" || u.Port() != "" {
		return ""
	}
	u.RawQuery, u.Fragment, u.ForceQuery = "", "", false
	return u.String()
}

func agendaFilters(args []string) (positional []string, query, series string, err error) {
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--search", "--series":
			if i+1 >= len(args) || strings.TrimSpace(args[i+1]) == "" {
				return nil, "", "", fmt.Errorf("%s requires a value", args[i])
			}
			if args[i] == "--search" {
				query = args[i+1]
			} else {
				series = args[i+1]
			}
			i++
		default:
			positional = append(positional, args[i])
		}
	}
	return positional, query, series, nil
}

func matchesAgenda(entry agendaEntry, query string, now time.Time) bool {
	haystack := strings.ToLower(strings.Join([]string{entry.Title, entry.Source, entry.Description, entry.Kind, entry.Presenter, entry.Language, entry.Topic,
		entry.Start.In(now.Location()).Format("Monday 15:04"), entry.End.In(now.Location()).Format("15:04")}, " "))
	for _, word := range strings.Fields(strings.ToLower(query)) {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

const agendaOverrideFile = "show-agenda-overrides.json"

type agendaOverride struct {
	Start, End time.Time
	Cancelled  bool
}

func readAgendaOverrides() (map[string]agendaOverride, error) {
	path, err := appConfigPath(agendaOverrideFile)
	if err != nil {
		return nil, err
	}
	return readOptionalJSON[map[string]agendaOverride](path)
}

func applyAgendaOverride(entry agendaEntry, overrides map[string]agendaOverride) agendaEntry {
	override, ok := overrides[entry.ID]
	if !ok || entry.Kind == "broadcast" {
		return entry
	}
	if override.Cancelled {
		entry.Cancelled = true
	} else if override.End.After(override.Start) {
		if entry.OriginalStart.IsZero() {
			entry.OriginalStart = entry.Start
		}
		entry.Start, entry.End = override.Start, override.End
	}
	return entry
}

func reviewAgendaOverride(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 2 && len(args) != 4 {
		return fmt.Errorf("use agenda-override cancel|clear ID or agenda-override move ID START END")
	}
	action, id := args[0], args[1]
	digest, radioID := strings.CutSuffix(id, "@dj-morsecode")
	if !agendaVideoID.MatchString(id) && (!radioID || len(digest) != 64 || strings.Trim(digest, "0123456789abcdef") != "") {
		return fmt.Errorf("use the radio or YouTube airing ID from show-agenda")
	}
	var override agendaOverride
	switch {
	case len(args) == 2 && action == "cancel":
		override.Cancelled = true
	case len(args) == 2 && action == "clear":
	case len(args) == 4 && action == "move":
		var a, b error
		override.Start, a = time.Parse(time.RFC3339, args[2])
		override.End, b = time.Parse(time.RFC3339, args[3])
		if a != nil || b != nil || !override.End.After(override.Start) || override.End.Sub(override.Start) > 24*time.Hour {
			return fmt.Errorf("provide an increasing RFC3339 start and end within 24 hours")
		}
	default:
		return fmt.Errorf("choose cancel, clear, or move")
	}
	path, err := appConfigPath(agendaOverrideFile)
	if err != nil {
		return err
	}
	current, err := readAgendaOverrides()
	if err != nil {
		return err
	}
	prior := current[id]
	fmt.Fprintf(out, "Apply personal override %q to %q?\n", action, id)
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return withStateLock(path, func() error {
		latest, err := readAgendaOverrides()
		if err != nil {
			return err
		}
		if latest[id] != prior {
			return errStateChanged
		}
		if latest == nil {
			latest = make(map[string]agendaOverride)
		}
		if action == "clear" {
			delete(latest, id)
		} else {
			latest[id] = override
		}
		return saveStateJSON(path, latest)
	})
}

// An explicit occurrence ID can survive a move across dates. Series-only
// rows need an unambiguous match on the same publisher-local day.
func preservePublisherAiringOrigins(previous, current stationSchedule) stationSchedule {
	loc, err := time.LoadLocation(current.TimeZone)
	if err != nil {
		return current
	}
	key := func(p radioProgram) string {
		if p.AiringID != "" {
			return "event\x00" + p.AiringID
		}
		return p.Start.In(loc).Format(time.DateOnly) + "\x00" + strings.ToLower(agendaSeriesName(p))
	}
	old := make(map[string][]radioProgram)
	count := make(map[string]int)
	for _, p := range previous.Programs {
		old[key(p)] = append(old[key(p)], p)
	}
	for _, p := range current.Programs {
		count[key(p)]++
	}
	for i, p := range current.Programs {
		id := key(p)
		if count[id] != 1 || len(old[id]) != 1 || !p.OriginalStart.IsZero() {
			continue
		}
		prior := old[id][0]
		current.Programs[i].OriginalStart, current.Programs[i].OriginalSeries = prior.OriginalStart, prior.OriginalSeries
		if prior.OriginalStart.IsZero() && !prior.Start.Equal(p.Start) {
			current.Programs[i].OriginalStart = prior.Start
		}
	}
	return current
}
