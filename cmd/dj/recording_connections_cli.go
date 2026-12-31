package main

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/metadata"
	"github.com/morsecodemedia/dj-morsecode/internal/musicbrainz"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

var recordingConnectionID = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)

func recordingConnectionsCLI(args []string, in io.Reader, out io.Writer) error {
	useRemote := len(args) > 1 && args[1] == "--remote"
	if useRemote {
		args = append([]string{args[0]}, args[2:]...)
	}
	if len(args) != 1 && len(args) != 3 || len(args) > 0 && !recordingConnectionID.MatchString(args[0]) {
		return fmt.Errorf("use recording-connections MUSICBRAINZ_ID [--remote] [--open NUMBER]")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	recording, err := musicbrainz.NewClient(djMusicBrainzUserAgent).LookupRecording(ctx, args[0])
	if err != nil {
		return fmt.Errorf("could not read recording metadata")
	}
	connections := musicbrainz.RecordingConnections(recording)
	var remoteCopies map[string][]source.MediaItem
	if useRemote && len(connections) > 0 {
		remoteCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		remoteCopies = loadRemoteRecordingCopies(remoteCtx, connections, out)
	}
	roots, err := configuredLocalLibraries()
	if err != nil {
		return err
	}
	local := model{MusicRoots: roots, MusicDirectory: configuredMusicDirectory()}
	indexed := local.cachedMusic(loadLocalIndex(localIndexPath()))
	for i, entry := range connections {
		fmt.Fprintf(out, "%d · %q · %q · %q\n", i+1, entry.Relation, entry.Name, entry.Artist)
		id := relationshipRecordingID(entry)
		if id == "" {
			continue
		}
		for _, item := range remoteCopies[id] {
			fmt.Fprintf(out, "  Available remote copy · %s · library %q · item %q\n", item.Ref.Source.Kind, item.Ref.Source.ID, item.Ref.ID)
		}
		for _, item := range indexed {
			if strings.EqualFold(item.RecordingID, id) {
				if _, err := local.localPlaybackPath(item); err == nil {
					fmt.Fprintf(out, "  Available indexed copy · %q\n", item.Ref.ID)
				}
			}
		}
	}
	if len(connections) == 0 {
		fmt.Fprintln(out, "No sourced relationships found.")
	}
	if len(args) == 1 {
		return nil
	}
	index, err := strconv.Atoi(args[2])
	if args[1] != "--open" || err != nil || index < 1 || index > len(connections) {
		return fmt.Errorf("select a listed relationship")
	}
	address := connections[index-1].URL
	if !strings.HasPrefix(address, "https://musicbrainz.org/") {
		return fmt.Errorf("no supported handoff for this relationship")
	}
	fmt.Fprintln(out, address)
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	return openInBrowser(address)
}

func relationshipRecordingID(entry metadata.RecordingConnection) string {
	id, ok := strings.CutPrefix(entry.URL, "https://musicbrainz.org/recording/")
	if !ok || !recordingConnectionID.MatchString(id) {
		return ""
	}
	return strings.ToLower(id)
}
