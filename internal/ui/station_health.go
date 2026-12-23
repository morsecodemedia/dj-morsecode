package ui

import (
	"fmt"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

const StationHealthControls = "/ search • tab filter • d duplicates • e compare • enter retry • r repair • p promote • esc back"

func RenderStationHealth(
	warnings []radio.StationHealthWarning,
	selected int,
	recent []observation.StationObservation,
	width int,
	status, query string,
) string {
	var rows []string
	if query != "" {
		rows = append(rows, "Search: "+query)
	}
	if len(warnings) == 0 && query != "" {
		rows = append(rows, "No matching stations with warnings.")
	} else if len(warnings) == 0 {
		rows = append(rows, fmt.Sprintf("No stations with %d consecutive failed tunes.", radio.StationHealthWarningThreshold))
	}
	for index, warning := range warnings {
		prefix := "  "
		if index == selected {
			prefix = "▶ "
		}
		name := warning.StationID
		if station, ok := radio.Find(warning.StationID); ok {
			name = station.Name
		}
		label := fmt.Sprintf("%s%s • %d failed tunes", prefix, name, warning.Failures)
		if warning.CoolingDown(time.Now()) {
			label += " • auto cooldown until " + warning.LastFailure.Add(radio.StationHealthCooldown).Local().Format("15:04")
		} else {
			label += " • last " + warning.LastFailure.Local().Format("2006-01-02 15:04")
		}
		rows = append(rows, label)
	}
	if len(recent) > 0 {
		rows = append(rows, "Recent outcomes")
		for _, event := range recent {
			label := "Failed"
			if event.Kind == observation.StationTuneConfirmed {
				label = "Confirmed"
			}
			rows = append(rows, event.ObservedAt.Local().Format("2006-01-02 15:04:05")+"  "+label)
		}
	}
	if status != "" {
		rows = append(rows, status)
	}
	return RenderWrappedControls("STATION HEALTH", rows, width, StationHealthControls)
}
