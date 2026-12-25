package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type setupSettings struct {
	MusicDirectory string
}

func appConfigPath(name string) (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "dj-morsecode", name), nil
}

func configuredMusicDirectory() string {
	if dir := os.Getenv("DJ_MORSECODE_MUSIC_DIR"); dir != "" {
		return dir
	}
	path, err := appConfigPath("setup.json")
	if err != nil {
		return ""
	}
	settings, _ := readOptionalJSON[setupSettings](path)
	return settings.MusicDirectory
}

func setup(input io.Reader, out io.Writer) error {
	if err := doctor(out); err != nil {
		return err
	}
	path, err := appConfigPath("setup.json")
	if err != nil {
		return err
	}
	settings, err := readOptionalJSON[setupSettings](path)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Setup settings will be saved to %s.\n", path)
	if roots, err := configuredLocalLibraries(); err == nil && len(roots) > 0 {
		fmt.Fprintf(out, "Found %d configured libraries.\n", len(roots))
	}
	if dir := configuredMusicDirectory(); dir != "" {
		fmt.Fprintf(out, "Current local music folder · %s\n", dir)
	} else if home, err := os.UserHomeDir(); err == nil {
		music := filepath.Join(home, "Music")
		if info, err := os.Stat(music); err == nil && info.IsDir() {
			fmt.Fprintf(out, "Found a local music folder · %s\n", music)
		}
	}
	fmt.Fprintln(out, "Enter a local music folder, or press Enter to keep the current setting.")
	scanner := bufio.NewScanner(input)
	if !scanner.Scan() {
		return scanner.Err()
	}
	if dir := strings.TrimSpace(scanner.Text()); dir != "" {
		if name, ok := strings.CutPrefix(dir, "~/"); ok {
			home, err := os.UserHomeDir()
			if err != nil {
				return err
			}
			dir = filepath.Join(home, name)
		}
		dir, err = filepath.Abs(dir)
		if err != nil {
			return err
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return errors.New("choose an existing music directory")
		}
		next := setupSettings{MusicDirectory: dir}
		if err := saveReviewedPreference(path, func() (setupSettings, error) {
			return readOptionalJSON[setupSettings](path)
		}, settings, next); err != nil {
			return err
		}
		fmt.Fprintln(out, "Local music folder saved. Environment settings take precedence when set.")
	}
	fmt.Fprintln(out, "To verify playback, enter the path to a local audio file you can play, or press Enter to finish.")
	if !scanner.Scan() {
		return scanner.Err()
	}
	if file := strings.TrimSpace(scanner.Text()); file != "" {
		file, err = filepath.Abs(file)
		if err != nil {
			return err
		}
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			return errors.New("choose an existing local audio file")
		}
		mpv, err := exec.LookPath("mpv")
		if err != nil {
			return err
		}
		if !verifyMediaAudio(mpv, file) {
			return errors.New("mpv could not verify the selected file")
		}
		fmt.Fprintln(out, "mpv decoded audio from the selected file.")
	}
	fmt.Fprintln(out, "Run dj to open Home.")
	return nil
}
