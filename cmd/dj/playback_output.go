package main

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/morsecodemedia/dj-morsecode/internal/player"
	"github.com/morsecodemedia/dj-morsecode/internal/player/mpv"
)

const playbackOutputFile = "playback-output.json"

type playbackOutput struct{ Device string }
type playbackOutputResult struct{ message string }

func managePlaybackOutput(args []string, out io.Writer) error {
	path, err := appConfigPath(playbackOutputFile)
	if err != nil {
		return err
	}
	if len(args) == 1 && args[0] == "reset" {
		return withStateLock(path, func() error { return saveStateJSON(path, playbackOutput{}) })
	}
	if !(len(args) == 0 || len(args) == 2 && args[0] == "set") {
		return fmt.Errorf("use audio-output [set DEVICE|reset]")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "mpv", "--no-config", "--audio-device=help")
	devices, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("could not list mpv audio devices")
	}
	if len(args) == 0 {
		preference, err := readOptionalJSON[playbackOutput](path)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Saved output %q\n", preferredOutputName(preference.Device))
		_, err = out.Write(devices)
		return err
	}
	device := args[1]
	if strings.TrimSpace(device) == "" || len(device) > 512 || strings.ContainsAny(device, "\r\n") ||
		!hasPrivateCueDevice(string(devices), device) {
		return fmt.Errorf("choose an exact device ID from dj audio-output")
	}
	return withStateLock(path, func() error {
		err := saveStateJSON(path, playbackOutput{Device: device})
		if err == nil {
			fmt.Fprintln(out, "Saved audio output for the next launch.")
		}
		return err
	})
}

func preferredOutputName(device string) string {
	if device == "" {
		return "auto"
	}
	return device
}

func selectPlaybackOutput(devices []mpv.AudioDevice, preferred string) (string, bool) {
	if preferred == "" || preferred == "auto" {
		return "auto", true
	}
	if slices.ContainsFunc(devices, func(device mpv.AudioDevice) bool { return device.Name == preferred }) {
		return preferred, true
	}
	return "auto", false
}

func startPlaybackOutput(p *player.Player) (playbackOutput, string) {
	path, err := appConfigPath(playbackOutputFile)
	if err != nil {
		return playbackOutput{}, "Could not read the audio output preference."
	}
	pref, err := readOptionalJSON[playbackOutput](path)
	if err != nil {
		return playbackOutput{}, "Could not read the audio output preference."
	}
	if preferredOutputName(pref.Device) == "auto" {
		return playbackOutput{}, ""
	}
	devices, err := p.AudioDevices()
	device, found := selectPlaybackOutput(devices, pref.Device)
	if err != nil || !found || p.SetAudioDevice(device) != nil {
		_ = p.SetAudioDevice("auto")
		return playbackOutput{}, "Preferred audio device unavailable. Using system default."
	}
	return pref, ""
}

func (m model) watchPlaybackOutput(now time.Time) (model, tea.Cmd) {
	p, pref := m.Player, m.PlaybackOutput.Device
	if p == nil || pref == "" || m.PlaybackOutputCheckPending || now.Sub(m.PlaybackOutputChecked) < 10*time.Second {
		return m, nil
	}
	m.PlaybackOutputChecked, m.PlaybackOutputCheckPending = now, true
	return m, func() tea.Msg {
		devices, err := p.AudioDevices()
		_, found := selectPlaybackOutput(devices, pref)
		if err != nil || found {
			return playbackOutputResult{}
		}
		if err := p.SetAudioDevice("auto"); err != nil {
			return playbackOutputResult{}
		}
		return playbackOutputResult{"Preferred audio device disconnected. Using system default."}
	}
}
