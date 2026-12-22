package main

import (
	"bufio"
	"bytes"
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type stationPreviewMsg struct {
	ID     uint64
	Status string
	Done   bool
}

func (m model) toggleStationPreview() (tea.Model, tea.Cmd) {
	return m.toggleStationPreviewURL(m.Directory.Draft.Proposal.StreamURL)
}

func (m model) toggleStationPreviewURL(address string) (tea.Model, tea.Cmd) {
	d := &m.Directory
	if d.StopPreview != nil {
		m.stopStationPreview()
		m.Directory.PreviewStatus = "Preview stopped."
		return m, nil
	}
	volume := 40.0
	if m.Player != nil {
		muted, current, ok := m.Player.AudioState()
		if !ok {
			d.PreviewStatus = "Could not read current playback volume."
			return m, nil
		}
		volume = current
		if muted {
			volume = 0
		} else if current > 0 {
			if err := m.Player.SetMuted(true); err != nil {
				d.PreviewStatus = "Could not mute current playback for the preview."
				return m, nil
			}
			d.RestoreAudio = true
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	d.StopPreview = cancel
	d.PreviewID++
	d.PreviewStatus = "Starting station preview…"
	events := make(chan stationPreviewMsg, 4)
	d.PreviewEvents = events
	id := d.PreviewID
	return m, func() tea.Msg {
		go runStationPreview(ctx, events, id, address, volume)
		return nextStationPreview(events, id)
	}
}

func nextStationPreview(events <-chan stationPreviewMsg, id uint64) stationPreviewMsg {
	if msg, ok := <-events; ok {
		return msg
	}
	return stationPreviewMsg{ID: id, Status: "Preview ended.", Done: true}
}

func (m *model) stopStationPreview() {
	d := &m.Directory
	if d.StopPreview != nil {
		d.StopPreview()
		d.StopPreview, d.PreviewEvents = nil, nil
	}
	if d.RestoreAudio {
		_ = m.Player.SetMuted(false)
		d.RestoreAudio = false
	}
}

func (m model) updateStationPreview(msg stationPreviewMsg) (tea.Model, tea.Cmd) {
	d := &m.Directory
	if d.StopPreview == nil || d.PreviewID != msg.ID {
		return m, nil
	}
	d.PreviewStatus = msg.Status
	if msg.Done {
		m.stopStationPreview()
		return m, nil
	}
	events := d.PreviewEvents
	return m, func() tea.Msg { return nextStationPreview(events, msg.ID) }
}

func runStationPreview(ctx context.Context, events chan<- stationPreviewMsg, id uint64, address string, volume float64) {
	send := func(status string, done bool) {
		select {
		case events <- stationPreviewMsg{id, status, done}:
		case <-ctx.Done():
			if done {
				select {
				case events <- stationPreviewMsg{id, status, true}:
				default:
				}
			}
		}
	}
	defer close(events)
	cmd := exec.CommandContext(ctx, "mpv", "--no-config", "--no-video", "--no-ytdl", "--load-scripts=no", "--autoload-files=no",
		"--load-unsafe-playlists=no", "--tls-verify=yes", "--length=15", "--volume="+strconv.FormatFloat(volume, 'f', 1, 64),
		"--msg-level=all=error,statusline=status", "--term-status-msg=DJ_PREVIEW|${=time-pos}|${audio-params/samplerate:0}|${metadata/by-key/icy-title:}|${metadata/by-key/artist:}|${metadata/by-key/title:}", "--", address)
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		send("Could not start mpv for preview.", true)
		return
	}
	scanner := bufio.NewScanner(out)
	scanner.Split(splitPreviewOutput)
	playing, previous := false, ""
	for scanner.Scan() {
		line, ok := strings.CutPrefix(scanner.Text(), "DJ_PREVIEW|")
		fields := strings.SplitN(line, "|", 5)
		if !ok || len(fields) != 5 {
			continue
		}
		position, err := strconv.ParseFloat(fields[0], 64)
		rate, _ := strconv.Atoi(fields[1])
		if err != nil || position <= 0 || rate <= 0 {
			continue
		}
		playing = true
		status := "Preview playing"
		title := cleanStationName(fields[2])
		if title == "" {
			title = cleanStationName(strings.Trim(strings.Join(fields[3:], " - "), " -"))
		}
		if title != "" {
			status += " • " + title
		}
		if status != previous {
			send(status, false)
			previous = status
		}
	}
	_ = out.Close()
	_ = cmd.Wait()
	if playing {
		send("Preview ended. Audio verified.", true)
	} else {
		send("Preview ended before audio started.", true)
	}
}

func splitPreviewOutput(data []byte, eof bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		return i + 1, data[:i], nil
	}
	if eof && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}
