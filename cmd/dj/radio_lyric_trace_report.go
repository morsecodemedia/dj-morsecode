package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

var lyricTraceEvents = []string{
	"station ended or recovering", "station playback started", "track boundary",
	"anchor changed", "correction changed", "cue advanced", "lookup state changed",
}

var lyricTraceAnchors = []string{
	"unavailable", "publisher", "observed boundary", "lost after discontinuity",
}

type traceDelay struct {
	count, min, max, total int64
}

func (d *traceDelay) observe(ms int64) {
	if d.count == 0 {
		d.min, d.max = ms, ms
	}
	d.count++
	d.min, d.max = min(d.min, ms), max(d.max, ms)
	d.total += ms
}

type lyricTraceReport struct {
	events, anchors                      map[string]int
	trackToAnchor, anchorToCue, cueDelay traceDelay
}

func summarizeLyricTrace(in io.Reader) (lyricTraceReport, error) {
	report := lyricTraceReport{events: make(map[string]int), anchors: make(map[string]int)}
	track, anchor, previous := int64(-1), int64(-1), int64(-1)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 1024), 4096)
	rows := 0
	for scanner.Scan() {
		rows++
		var row radioLyricTraceRow
		if rows > 256 || json.Unmarshal(scanner.Bytes(), &row) != nil ||
			row.ElapsedMS < 0 || row.ElapsedMS < previous || row.ElapsedMS > 120000 ||
			row.CorrectionMS < -maxRadioLyricOffsetMS || row.CorrectionMS > maxRadioLyricOffsetMS {
			return report, fmt.Errorf("invalid lyric trace row %d", rows)
		}
		var knownEvent, knownAnchor bool
		for _, name := range lyricTraceEvents {
			knownEvent = knownEvent || row.Event == name
		}
		for _, name := range lyricTraceAnchors {
			knownAnchor = knownAnchor || row.Anchor == name
		}
		if !knownEvent || !knownAnchor {
			return report, fmt.Errorf("unknown event or clock source at lyric trace row %d", rows)
		}
		previous = row.ElapsedMS
		report.events[row.Event]++
		report.anchors[row.Anchor]++
		switch row.Event {
		case "station ended or recovering", "station playback started":
			track, anchor = -1, -1
		case "track boundary":
			track, anchor = row.ElapsedMS, -1
		}

		if row.Anchor != "publisher" && row.Anchor != "observed boundary" {
			anchor = -1
			continue
		}
		if anchor < 0 {
			anchor = row.ElapsedMS
			if track >= 0 {
				report.trackToAnchor.observe(anchor - track)
				track = -1
			}
		}
		if row.Event == "cue advanced" && row.CueDelayMS != nil {
			if *row.CueDelayMS < -86400000 || *row.CueDelayMS > 86400000 {
				return report, fmt.Errorf("cue delay out of range at lyric trace row %d", rows)
			}
			report.cueDelay.observe(*row.CueDelayMS)
			report.anchorToCue.observe(row.ElapsedMS - anchor)
		}
	}
	if scanner.Err() != nil {
		return report, fmt.Errorf("could not read bounded lyric trace")
	}
	return report, nil
}

func reportLyricTraces(paths []string, out io.Writer) error {
	reports := make([]lyricTraceReport, 0, len(paths))
	for i, path := range paths {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 256*4096 {
			return fmt.Errorf("trace %d must be a readable bounded regular file", i+1)
		}
		file, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("could not open trace %d", i+1)
		}
		report, err := summarizeLyricTrace(file)
		_ = file.Close()
		if err != nil {
			return fmt.Errorf("trace %d: %w", i+1, err)
		}
		reports = append(reports, report)
	}
	for i, report := range reports {
		fmt.Fprintf(out, "Trace %d\n", i+1)
		for _, name := range lyricTraceEvents {
			fmt.Fprintf(out, "  %s: %d\n", name, report.events[name])
		}
		for _, name := range lyricTraceAnchors {
			fmt.Fprintf(out, "  clock %s: %d\n", name, report.anchors[name])
		}
		for _, metric := range []struct {
			name  string
			delay traceDelay
		}{
			{"track boundary to first known anchor", report.trackToAnchor},
			{"anchor to cue advance", report.anchorToCue},
			{"cue delay relative to lyric timestamp", report.cueDelay},
		} {
			d := metric.delay
			if d.count == 0 {
				fmt.Fprintf(out, "  %s: unavailable\n", metric.name)
			} else {
				fmt.Fprintf(out, "  %s: %d samples, mean %.1f ms, range %+d to %+d ms\n", metric.name,
					d.count, float64(d.total)/float64(d.count), d.min, d.max)
			}
		}
	}
	if len(reports) == 2 && reports[0].cueDelay.count > 0 && reports[1].cueDelay.count > 0 {
		a, b := reports[0].cueDelay, reports[1].cueDelay
		fmt.Fprintf(out, "Mean cue delay change (trace 2 minus trace 1): %+.1f ms\n",
			float64(b.total)/float64(b.count)-float64(a.total)/float64(a.count))
	}
	return nil
}
