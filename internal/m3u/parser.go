package m3u

import (
	"bufio"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

type Entry struct {
	Ref source.ItemRef

	Duration int
}

func Parse(
	reader io.Reader,
	origin source.Source,
) ([]Entry, error) {

	scanner := bufio.NewScanner(
		reader,
	)

	var entries []Entry
	var pendingName, pendingID string
	var pendingDuration int
	first := true

	for scanner.Scan() {

		line := strings.TrimSpace(
			scanner.Text(),
		)
		if first {
			line = strings.TrimSpace(strings.TrimPrefix(line, "\uFEFF"))
			first = false
		}

		if line == "" {
			continue
		}

		if strings.HasPrefix(
			line,
			"#EXTINF:",
		) {

			pendingDuration,
				pendingName, pendingID =
				parseEXTINF(line)

			continue
		}

		if strings.HasPrefix(
			line,
			"#",
		) {

			continue
		}
		if strings.ContainsFunc(line, unicode.IsControl) {
			pendingName, pendingID, pendingDuration = "", "", 0
			continue
		}

		entries = append(
			entries,
			Entry{
				Ref: source.ItemRef{
					Source: origin,
					ID:     pendingID,
					URI:    line,
					Name:   pendingName,
				},
				Duration: pendingDuration,
			},
		)

		pendingName, pendingID = "", ""
		pendingDuration = 0

	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return entries, nil

}

var feedEntryID = regexp.MustCompile(`(?i)(?:^|\s)tvg-id="([^"]+)"`)

func parseEXTINF(line string) (int, string, string) {
	value := strings.TrimPrefix(line, "#EXTINF:")
	inQuotes := false
	meta, name := value, ""
	for i, char := range value {
		if char == '"' {
			inQuotes = !inQuotes
		}
		if char == ',' && !inQuotes {
			meta, name = value[:i], strings.TrimSpace(value[i+1:])
			break
		}
	}
	duration := 0
	if fields := strings.Fields(meta); len(fields) > 0 {
		duration, _ = strconv.Atoi(fields[0])
	}
	id := ""
	if match := feedEntryID.FindStringSubmatch(meta); match != nil {
		id = strings.TrimSpace(match[1])
	}
	return duration, name, id
}
