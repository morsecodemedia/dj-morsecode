package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/observation"
)

func importFilteredHistory(args []string, in io.Reader, out io.Writer) error {
	if len(args) != 4 {
		return fmt.Errorf("use dj history-import JOURNAL FROM TO station,media,track")
	}
	from, err := time.ParseInLocation(time.DateOnly, args[1], time.Local)
	if err != nil {
		return err
	}
	to, err := time.ParseInLocation(time.DateOnly, args[2], time.Local)
	if err != nil || to.Before(from) {
		return fmt.Errorf("provide an inclusive end date at or after the start date")
	}
	window := observation.HistoryRange{From: from, Until: to.AddDate(0, 0, 1)}
	for _, kind := range strings.Split(args[3], ",") {
		switch kind {
		case "station":
			window.Stations = true
		case "media":
			window.Media = true
		case "track":
			window.Tracks = true
		default:
			return fmt.Errorf("unknown history type %q", kind)
		}
	}
	file, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, (32<<20)+1))
	if err != nil {
		return err
	}
	sink := observation.OpenUserListeningSink()
	count, err := sink.ImportListeningHistory(bytes.NewReader(raw), window, false)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "%d new listening events match this review.\n", count)
	if count == 0 {
		return nil
	}
	approved, err := confirmTransfer(in, out)
	if err != nil || !approved {
		return err
	}
	count, err = sink.ImportListeningHistory(bytes.NewReader(raw), window, true)
	if err == nil {
		fmt.Fprintf(out, "Imported %d listening events. Restart DJ MorseCode to reload history.\n", count)
	}
	return err
}
