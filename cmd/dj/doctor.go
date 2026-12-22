package main

import (
	"context"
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

func doctor(out io.Writer) error {
	fmt.Fprintf(out, "DJ MorseCode on %s/%s (%s)\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	requiredMissing := false
	for _, name := range []string{"mpv", "ffprobe", "yt-dlp"} {
		path, err := exec.LookPath(name)
		if err != nil {
			fmt.Fprintf(out, "Missing %s. Install it through your package manager.\n", name)
			requiredMissing = requiredMissing || name == "mpv"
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
			fmt.Fprintf(out, "Found %s, but its version check failed. Check the installation.\n", name)
			requiredMissing = requiredMissing || name == "mpv"
			continue
		}
		fmt.Fprintf(out, "OK %s  %s\n", name, safeDiagnostic(version))
	}
	for _, location := range []struct {
		Label  string
		Locate func() (string, error)
	}{{"config", os.UserConfigDir}, {"cache", os.UserCacheDir}} {
		root, err := location.Locate()
		if err != nil {
			fmt.Fprintf(out, "Missing %s directory setting. Check your user environment.\n", location.Label)
			requiredMissing = requiredMissing || location.Label == "config"
			continue
		}
		dir := filepath.Join(root, "dj-morsecode")
		info, err := os.Stat(dir)
		switch {
		case os.IsNotExist(err):
			fmt.Fprintf(out, "Ready to create %s directory at %s\n", location.Label, dir)
		case err != nil || !info.IsDir():
			fmt.Fprintf(out, "Cannot access %s directory at %s. Check permissions and the path.\n", location.Label, dir)
			requiredMissing = requiredMissing || location.Label == "config"
		default:
			fmt.Fprintf(out, "OK %s directory at %s\n", location.Label, dir)
		}
	}
	for _, pair := range []struct{ Name, Config, Credential string }{
		{"Jellyfin", "DJ_MORSECODE_JELLYFIN_URL", "DJ_MORSECODE_JELLYFIN_USERNAME"},
		{"Navidrome", "DJ_MORSECODE_NAVIDROME_URL", "DJ_MORSECODE_NAVIDROME_API_KEY"},
		{"Apple Music", "", applemusic.TokenEnv},
		{"Last.fm", "", "LASTFM_API_KEY"},
	} {
		configured := pair.Config == "" || os.Getenv(pair.Config) != ""
		credential := os.Getenv(pair.Credential) != ""
		if configured && credential {
			fmt.Fprintln(out, "Configured "+pair.Name)
		} else if pair.Config != "" && (configured || credential) {
			fmt.Fprintf(out, "Incomplete %s settings. Set %s and %s.\n", pair.Name, pair.Config, pair.Credential)
		} else {
			fmt.Fprintln(out, "Optional "+pair.Name+" is disabled.")
		}
	}
	if dir := os.Getenv("DJ_MORSECODE_MUSIC_DIR"); dir != "" {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			fmt.Fprintln(out, "Local library path is unavailable. Check DJ_MORSECODE_MUSIC_DIR.")
		} else {
			fmt.Fprintln(out, "OK local library directory")
		}
	}
	if requiredMissing {
		return fmt.Errorf("one or more required checks failed")
	}
	return nil
}
