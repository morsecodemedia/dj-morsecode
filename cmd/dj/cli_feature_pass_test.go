package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/library"
	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func TestApprovedBroadcastPathRejectsEscapingSymlink(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	file := filepath.Join(other, "fixture.wav")
	if err := os.WriteFile(file, smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file, filepath.Join(root, "fixture.wav")); err != nil {
		t.Fatal(err)
	}
	if _, err := approvedBroadcastPath(broadcastSegment{ApprovedForBroadcast: true, File: "fixture.wav"}, root); err == nil {
		t.Fatal("external local file accepted")
	}
}

func TestAudiobookManifestControlsLibraryFormatAndOrder(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"a.wav", "b.wav", "song.wav"} {
		if err := os.WriteFile(filepath.Join(root, name), smokeWAV(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "audiobook.parts.json"), []byte(`{"Parts":["b.wav","a.wav"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	items, err := (library.MediaCatalog{Directory: root}).Items(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 3 || items[0].Kind != source.MediaAudiobook || items[2].Kind != source.MediaTrack {
		t.Fatalf("incorrect item kinds: %+v", items)
	}
	book := localBookGroup(items, items[0])
	if len(book.Items) != 2 || book.Items[0].Ref.ID != "b.wav" {
		t.Fatalf("incorrect part order: %+v", book)
	}
}

func TestPublicBroadcastListingOmitsPrivateDestination(t *testing.T) {
	setStationImportConfig(t)
	now := time.Now().UTC()
	path, err := appConfigPath(broadcastScheduleFile)
	if err != nil {
		t.Fatal(err)
	}
	row := broadcastAiring{Title: "Public fixture", Status: "scheduled", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour),
		Plan: "producer-fixture-sentinel", Artifact: "private-fixture", Destination: broadcastDestination{URL: "https://fixture-secret.test/source", Username: "secret"}}
	if err := saveStateJSON(path, map[string]broadcastAiring{"fixture": row}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := writePublicBroadcastListing([]string{"https://example.test/listen"}, &out, now); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "secret") || strings.Contains(out.String(), "private-fixture") || strings.Contains(out.String(), "producer-") || !strings.Contains(out.String(), "Public fixture") {
		t.Fatalf("unexpected listing %s", &out)
	}
}

type interruptedCatalogFixture struct {
	fixtureRevisionCatalog
	interrupt bool
	offsets   []int
}

func (c *interruptedCatalogFixture) CatalogTrackPage(ctx context.Context, offset, limit int) ([]source.MediaItem, int, error) {
	c.offsets = append(c.offsets, offset)
	if offset >= 100 && c.interrupt {
		return nil, 0, errors.New("fixture interrupted")
	}
	return c.fixtureRevisionCatalog.CatalogTrackPage(ctx, offset, limit)
}

func TestRevisionCheckpointResumesWithoutChangingBaseline(t *testing.T) {
	setStationImportConfig(t)
	items := make(fixtureRemoteCatalog, 151)
	for i := range items {
		items[i] = source.MediaItem{Kind: source.MediaTrack, Ref: source.ItemRef{ID: fmt.Sprint(i), Source: items.CatalogSource()}}
	}
	client := &interruptedCatalogFixture{fixtureRevisionCatalog: fixtureRevisionCatalog{revision: "revision-one", fixtureRemoteCatalog: items}, interrupt: true}
	if _, _, err := refreshRemoteCatalog(t.Context(), client, true, false); err == nil {
		t.Fatal("interrupted scan succeeded")
	}
	client.interrupt = false
	client.offsets = nil
	replay, _, err := refreshRemoteCatalog(t.Context(), client, true, false)
	if err != nil || len(client.offsets) != 1 || client.offsets[0] != 100 || replay.Added != 151 {
		t.Fatalf("resume %+v offsets %v error %v", replay, client.offsets, err)
	}
}

func TestMusicHandoffReviewsPlaylistContextChange(t *testing.T) {
	setStationImportConfig(t)
	link := "https://music.youtube.com/watch?v=1plPyJdXKIY&list=PL_original"
	if err := musicHandoffCLI([]string{"save", link}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	next := strings.Replace(link, "PL_original", "PL_revised", 1)
	if err := musicHandoffCLI([]string{"save", next}, strings.NewReader("yes\n"), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "PL_original") || !strings.Contains(out.String(), "PL_revised") {
		t.Fatal("missing destination review")
	}
	dir, _ := musicLinksDir()
	links, err := readMusicLinks(dir)
	if err != nil || len(links) != 1 || links[0].PlaylistID != "PL_revised" {
		t.Fatalf("unexpected links %v %v", links, err)
	}
}

func TestKeyringFailedLookupIsThrottled(t *testing.T) {
	const name = "fixture-keyring"
	defer clearCredentialFailure(name)
	now := time.Now()
	count := 0
	read := func(string) string { count++; return "" }
	keyringLookup(name, now, read)
	keyringLookup(name, now.Add(time.Second), read)
	keyringLookup(name, now.Add(2*time.Minute), read)
	if count != 2 {
		t.Fatalf("unexpected prompt count %d", count)
	}
}

func TestOfflineBundleRoundTripAndProtect(t *testing.T) {
	setStationImportConfig(t)
	item := source.MediaItem{Kind: source.MediaEpisode, Title: "Fixture", Ref: source.ItemRef{ID: "fixture", URI: "https://example.test/episode.wav", Source: source.Source{Kind: source.KindPodcast, URI: "https://example.test/feed"}}}
	path, err := podcastDownloadPath(item)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	audio := filepath.Join(t.TempDir(), "fixture.wav")
	if err := os.WriteFile(audio, smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := installEpisodeDownload(audio, path, int64(len(smokeWAV())), item); err != nil {
		t.Fatal(err)
	}
	if err := saveStateJSON(path+".keep", true); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "bundle")
	id := strings.TrimSuffix(filepath.Base(path), ".audio")
	if err := offlineMigrationCLI([]string{"export", bundle, id}, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", ".json", offlineIntegritySuffix, ".keep"} {
		if err := os.Remove(path + suffix); err != nil {
			t.Fatal(err)
		}
	}
	if err := offlineMigrationCLI([]string{"import", bundle}, strings.NewReader("yes\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	items, err := downloadedEpisodes()
	if err != nil || len(items) != 1 || !episodeProtected(item) {
		t.Fatalf("restore incomplete: %v %v", items, err)
	}
}

func TestAudiobookOffsetPicksFollowingPartAtBoundary(t *testing.T) {
	items := []source.MediaItem{{Duration: time.Minute}, {Duration: 2 * time.Minute}}
	part, offset, err := locateAudiobookOffset(items, time.Minute)
	if err != nil || part != 1 || offset != 0 {
		t.Fatalf("boundary maps to part %d at %s: %v", part, offset, err)
	}
	if _, _, err := locateAudiobookOffset(items, 3*time.Minute); err == nil {
		t.Fatal("accepted end of book as a resume location")
	}
}

func TestPublisherICalendarKeepsMovedOccurrenceIdentity(t *testing.T) {
	before := `BEGIN:VCALENDAR
BEGIN:VEVENT
UID:fixture
SUMMARY:Fixture
DTSTART:20270105T140000Z
DTEND:20270105T150000Z
RRULE:FREQ=WEEKLY
END:VEVENT
END:VCALENDAR`
	after := strings.Replace(before, "END:VCALENDAR", `BEGIN:VEVENT
UID:fixture
RECURRENCE-ID:20270105T140000Z
SUMMARY:Fixture moved
CATEGORIES:Talk
X-PRESENTER:Example
DTSTART:20270106T140000Z
DTEND:20270106T150000Z
END:VEVENT
END:VCALENDAR`, 1)
	now := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	old, err := decodeStationSchedule([]byte(before), "text/calendar", now)
	if err != nil {
		t.Fatal(err)
	}
	current, err := decodeStationSchedule([]byte(after), "text/calendar", now)
	if err != nil {
		t.Fatal(err)
	}
	if len(old.Programs) < 1 || len(current.Programs) < 1 || old.Programs[0].AiringID != current.Programs[0].AiringID ||
		current.Programs[0].Start.Day() != 6 || current.Programs[0].Presenter != "Example" {
		t.Fatalf("unexpected changed schedule: %+v", current.Programs)
	}
}

func TestPreparedBroadcastPublishesOnlyExplicitTitle(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg unavailable")
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "fixture.wav"), smokeWAV(), 0600); err != nil {
		t.Fatal(err)
	}
	rundown := broadcastRundown{
		Name: "Private producer name fixture", PublicTitle: "Public title fixture", SlotSeconds: 1,
		Segments: []broadcastSegment{{Kind: "audio", Title: "Private cue fixture", Seconds: 1, File: "fixture.wav", ApprovedForBroadcast: true}},
	}
	encoded, err := prepareBroadcastAudio(t.Context(), rundown, root, root, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("OpusTags")) || !bytes.Contains(data, []byte("TITLE=Public title fixture")) ||
		bytes.Contains(data, []byte("Private")) {
		t.Fatal("unexpected Ogg stream metadata")
	}
}

func TestMigrationArtifactFingerprintRejectsChange(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "state.json")
	if err := os.WriteFile(file, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := snapshotMigrationFile(dir, "state.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("later"), 0600); err != nil {
		t.Fatal(err)
	}
	after, err := snapshotMigrationFile(dir, "state.json")
	if err != nil || before == after {
		t.Fatalf("changed artifact reused fingerprint: %v", err)
	}
}

func TestManualCrossfadeRampsBetweenApprovedBeds(t *testing.T) {
	mixer := newLiveProgramMixer()
	mixer.musicPercent.Store(100)
	bed := func(sample int16) *liveBed {
		b := &liveBed{frames: make(chan []byte, 1), cancel: func() {}}
		frame := make([]byte, livePCMBlockBytes)
		for i := 0; i < len(frame); i += 2 {
			binary.LittleEndian.PutUint16(frame[i:], uint16(sample))
		}
		b.frames <- frame
		return b
	}
	mixer.replaceBed(bed(10000))
	mixer.switchBed(bed(-10000), 20)
	pcm := make([]byte, livePCMBlockBytes)
	mixer.mix(pcm, 0)
	first := int16(binary.LittleEndian.Uint16(pcm))
	last := int16(binary.LittleEndian.Uint16(pcm[len(pcm)-2:]))
	if first < 9900 || last > -9900 || mixer.fade != nil {
		t.Fatalf("crossfade levels %d to %d", first, last)
	}
}

func TestPublisherExplicitOccurrenceCarriesOriginAcrossDays(t *testing.T) {
	at := time.Date(2027, 1, 4, 20, 0, 0, 0, time.UTC)
	first := stationSchedule{TimeZone: "UTC", Programs: []radioProgram{{Title: "Show", AiringID: "one", Start: at}}}
	next := stationSchedule{TimeZone: "UTC", Programs: []radioProgram{{Title: "Show", AiringID: "one", Start: at.AddDate(0, 0, 1)}}}
	merged := preservePublisherAiringOrigins(first, next)
	if !merged.Programs[0].OriginalStart.Equal(at) {
		t.Fatal("cross-day move lost original airtime")
	}
}
