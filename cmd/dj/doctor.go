package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/applemusic"
)

type doctorCheck struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Detail   string `json:"detail,omitempty"`
	Fix      string `json:"fix,omitempty"`
	Required bool   `json:"required,omitempty"`
}

type doctorReport struct {
	OS           string        `json:"os"`
	Architecture string        `json:"architecture"`
	Go           string        `json:"go"`
	Checks       []doctorCheck `json:"checks"`
}

func doctor(out io.Writer, structured ...bool) error {
	report := inspectInstallation()
	if len(structured) > 0 && structured[0] {
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "DJ MorseCode on %s/%s (%s)\n", report.OS, report.Architecture, report.Go)
		for _, check := range report.Checks {
			fmt.Fprintf(out, "%s %s", check.Status, check.Name)
			if check.Detail != "" {
				fmt.Fprintf(out, " · %s", check.Detail)
			}
			if check.Fix != "" {
				fmt.Fprintf(out, "\n  %s", check.Fix)
			}
			fmt.Fprintln(out)
		}
	}
	for _, check := range report.Checks {
		if check.Required && check.Status != "OK" && check.Status != "Ready" {
			return errors.New("one or more required checks failed")
		}
	}
	return nil
}

func toolInstallHint(name string) string {
	if name == "ffprobe" {
		name = "ffmpeg"
	}
	switch runtime.GOOS {
	case "darwin":
		return "Install or repair the dependency with Homebrew using brew install " + name + "."
	case "linux":
		return "Install " + name + " with your distribution’s package manager. On Debian or Ubuntu, use sudo apt install " + name + "."
	default:
		return "Install " + name + " and confirm it is available on PATH."
	}
}

func inspectInstallation() doctorReport {
	report := doctorReport{OS: runtime.GOOS, Architecture: runtime.GOARCH, Go: runtime.Version()}
	add := func(check doctorCheck) { report.Checks = append(report.Checks, check) }
	for _, name := range []string{"mpv", "ffprobe", "yt-dlp"} {
		path, err := exec.LookPath(name)
		if err != nil {
			add(doctorCheck{Name: name, Status: "Missing", Fix: toolInstallHint(name), Required: name == "mpv"})
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		flag := "--version"
		if name == "ffprobe" {
			flag = "-version"
		}
		data, err := exec.CommandContext(ctx, path, flag).Output()
		cancel()
		version, _, _ := strings.Cut(string(data), "\n")
		if err != nil || version == "" {
			add(doctorCheck{Name: name, Status: "Failed", Detail: "Version check failed.", Fix: toolInstallHint(name), Required: name == "mpv"})
			continue
		}
		add(doctorCheck{Name: name, Status: "OK", Detail: safeDiagnostic(version), Required: name == "mpv"})
	}
	for _, location := range []struct {
		Label  string
		Locate func() (string, error)
	}{{"config", os.UserConfigDir}, {"cache", os.UserCacheDir}} {
		check := doctorCheck{Name: location.Label + " directory", Status: "OK", Required: location.Label == "config"}
		root, err := location.Locate()
		if err != nil {
			check.Status, check.Fix = "Missing", "Set a valid user home or XDG directory."
		} else {
			check.Detail = filepath.Join(root, "dj-morsecode")
			info, err := os.Stat(check.Detail)
			if os.IsNotExist(err) {
				check.Status = "Ready"
			} else if err != nil || !info.IsDir() {
				check.Status, check.Fix = "Failed", "Check that the path is a directory and that your user can access it."
			}
		}
		add(check)
	}
	for _, pair := range []struct{ Name, Config, Credential string }{
		{"Jellyfin", "DJ_MORSECODE_JELLYFIN_URL", "DJ_MORSECODE_JELLYFIN_USERNAME"},
		{"Navidrome", "DJ_MORSECODE_NAVIDROME_URL", "DJ_MORSECODE_NAVIDROME_API_KEY"},
		{"Apple Music", "", applemusic.TokenEnv},
		{"Last.fm", "", "LASTFM_API_KEY"},
	} {
		configured := pair.Config == "" || os.Getenv(pair.Config) != ""
		credential := os.Getenv(pair.Credential) != ""
		check := doctorCheck{Name: pair.Name, Status: "Disabled"}
		if configured && credential {
			check.Status = "Configured"
		} else if pair.Config != "" && (configured || credential) {
			check.Status, check.Fix = "Incomplete", "Set "+pair.Config+" and "+pair.Credential+"."
		}
		add(check)
	}
	if dir := configuredMusicDirectory(); dir != "" {
		check := doctorCheck{Name: "local library directory", Status: "OK"}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			check.Status, check.Fix = "Unavailable", "Use dj setup to choose a folder or correct DJ_MORSECODE_MUSIC_DIR."
		}
		add(check)
	}
	return report
}
