package ui

import (
	"fmt"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
	"github.com/morsecodemedia/dj-morsecode/internal/radio"
)

func RenderStationHealth(
	warnings []radio.StationHealthWarning,
	selected int,
	recent []observation.StationObservation,
	width int,
	status string,
) string {
	var rows []string
	if len(warnings) == 0 {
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
		rows = append(rows, fmt.Sprintf("%s%s • %d failed tunes • last %s", prefix, name, warning.Failures, warning.LastFailure.Local().Format("2006-01-02 15:04")))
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
	return RenderInfoList("STATION HEALTH", rows, width, "↑/↓ select • enter retry • r repair • p promote • tab endpoints • esc back")
}
