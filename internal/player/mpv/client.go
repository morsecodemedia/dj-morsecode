package mpv

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"
)

const requestTimeout = 500 * time.Millisecond

type Client struct {
	conn        net.Conn
	reader      *bufio.Reader
	partial     []byte
	mu          sync.Mutex
	nextID      int64
	timeout     time.Duration
	redirects   map[int64]int64
	loadRoot    int64
	activeEntry int64
	entryPlayed bool
	playbackEnd PlaybackEnd
	retryAfter  time.Time
	lastTimeout error
}

type message struct {
	RequestID   int64           `json:"request_id"`
	Data        json.RawMessage `json:"data"`
	Error       string          `json:"error"`
	Event       string          `json:"event"`
	Reason      string          `json:"reason"`
	FileError   string          `json:"file_error"`
	EntryID     int64           `json:"playlist_entry_id"`
	InsertID    int64           `json:"playlist_insert_id"`
	InsertCount int64           `json:"playlist_insert_num_entries"`
}

func Connect(socket string) (*Client, error) {
	conn, err := net.DialTimeout("unix", socket, requestTimeout)
	if err != nil {
		return nil, err
	}
	return newClient(conn, requestTimeout), nil
}

func newClient(conn net.Conn, timeout time.Duration) *Client {
	reader := bufio.NewReader(conn)
	return &Client{conn: conn, reader: reader, timeout: timeout, redirects: make(map[int64]int64)}
}

func (c *Client) Close() error {
	return c.conn.Close()
}

func (c *Client) request(args ...any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if time.Now().Before(c.retryAfter) {
		return nil, c.lastTimeout
	}
	c.nextID++
	req := struct {
		Command []any `json:"command"`
		ID      int64 `json:"request_id"`
	}{args, c.nextID}
	if err := c.conn.SetDeadline(time.Now().Add(c.timeout)); err != nil {
		return nil, err
	}
	if err := json.NewEncoder(c.conn).Encode(req); err != nil {
		return nil, c.ioError(args[0], err)
	}

	for {
		line, err := c.reader.ReadBytes('\n')
		c.partial = append(c.partial, line...)
		if err != nil {
			return nil, c.ioError(args[0], err)
		}
		var reply message
		err = json.Unmarshal(c.partial, &reply)
		c.partial = c.partial[:0]
		if err != nil {
			continue
		}
		if reply.Event != "" {
			c.observeEvent(reply)
			continue
		}
		if reply.RequestID != req.ID {
			continue
		}
		if reply.Error != "success" {
			return nil, fmt.Errorf("mpv %v: %s", args[0], reply.Error)
		}
		if args[0] == "loadfile" {
			var load message
			if json.Unmarshal(reply.Data, &load) == nil {
				c.loadRoot = load.EntryID
				for child, root := range c.redirects {
					if root != c.loadRoot {
						delete(c.redirects, child)
					}
				}
			}
		}
		return reply.Data, nil
	}
}

func (c *Client) ioError(command any, err error) error {
	result := fmt.Errorf("mpv %v: %w", command, err)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		c.retryAfter = time.Now().Add(c.timeout)
		c.lastTimeout = result
	}
	return result
}

type PlaybackEnd struct {
	RootID    int64
	Reason    string
	FileError string
	Played    bool
}

func (c *Client) PlaybackEnd() PlaybackEnd {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.playbackEnd
}

func (c *Client) observeEvent(event message) {
	switch event.Event {
	case "start-file":
		c.activeEntry, c.entryPlayed = event.EntryID, false
	case "playback-restart":
		c.entryPlayed = true
	case "end-file":
		root := event.EntryID
		if parent := c.redirects[root]; parent != 0 {
			root = parent
		}
		if event.Reason != "redirect" {
			c.playbackEnd = PlaybackEnd{RootID: root, Reason: event.Reason, FileError: event.FileError, Played: c.activeEntry == event.EntryID && c.entryPlayed}
			return
		}
		if event.InsertID <= 0 || root != c.loadRoot {
			return
		}
		for offset := int64(0); offset < event.InsertCount; offset++ {
			c.redirects[event.InsertID+offset] = root
		}
	}
}

func getProperty[T any](c *Client, property string) (T, error) {
	var zero T
	data, err := c.request("get_property", property)
	if err != nil {
		return zero, fmt.Errorf("%s: %w", property, err)
	}
	var value *T
	if err := json.Unmarshal(data, &value); err != nil {
		return zero, fmt.Errorf("%s: %w", property, err)
	}
	if value == nil {
		return zero, fmt.Errorf("mpv property %q unavailable", property)
	}
	return *value, nil
}

func (c *Client) setProperty(property string, value any) error {
	_, err := c.request("set_property", property, value)
	return err
}

type PlaylistEntry struct {
	ID      int64 `json:"id"`
	Playing bool  `json:"playing"`
}

func (c *Client) PlayingEntry() (PlaylistEntry, int64, error) {
	playlist, err := getProperty[[]PlaylistEntry](c, "playlist")
	if err != nil {
		return PlaylistEntry{}, 0, err
	}
	for _, entry := range playlist {
		if entry.Playing {
			c.mu.Lock()
			root := c.redirects[entry.ID]
			c.mu.Unlock()
			if root == 0 {
				root = entry.ID
			}
			return entry, root, nil
		}
	}
	return PlaylistEntry{}, 0, nil
}

func (c *Client) Stop() error {
	_, err := c.request("stop")
	return err
}

func (c *Client) DemuxerViaNetwork() (bool, error) {

	return getProperty[bool](c,
		"demuxer-via-network",
	)

}

func (c *Client) CoreIdle() (bool, error) {

	return getProperty[bool](c,
		"core-idle",
	)

}

func (c *Client) Paused() (bool, error) {

	return getProperty[bool](c,
		"pause",
	)

}

func (c *Client) SetPaused(
	paused bool,
) error {

	return c.setProperty(
		"pause",
		paused,
	)

}

func (c *Client) Muted() (bool, error) {

	return getProperty[bool](c,
		"mute",
	)

}

func (c *Client) SetMuted(
	muted bool,
) error {

	return c.setProperty(
		"mute",
		muted,
	)

}

func (c *Client) Volume() (float64, error) {

	return getProperty[float64](c,
		"volume",
	)

}

func (c *Client) SetVolume(
	volume float64,
) error {

	return c.setProperty(
		"volume",
		volume,
	)

}

func (c *Client) Load(path string) (int64, error) {
	return c.load(path, nil)
}

func (c *Client) LoadRemote(path string, youtube bool) (int64, error) {
	options := map[string]string{"load-unsafe-playlists": "no", "ytdl": "no"}
	if youtube {
		options["ytdl"] = "yes"
	}
	return c.load(path, options)
}

func (c *Client) load(path string, options map[string]string) (int64, error) {
	args := []any{"loadfile", path, "replace"}
	if options != nil {
		args = append(args, -1, options)
	}
	data, err := c.request(args...)
	if err != nil {
		return 0, err
	}
	var reply message
	if err := json.Unmarshal(data, &reply); err != nil {
		return 0, fmt.Errorf("mpv load entry: %w", err)
	}
	if reply.EntryID <= 0 {
		return 0, fmt.Errorf("mpv did not identify the new playlist entry")
	}
	return reply.EntryID, nil
}

func (c *Client) MediaTitle() (string, error) {
	return getProperty[string](c, "media-title")
}

func (c *Client) Artist() (string, error) {
	return getProperty[string](c, "metadata/by-key/artist")
}

func (c *Client) Title() (string, error) {
	return getProperty[string](c, "metadata/by-key/title")
}

func (c *Client) Metadata() (map[string]string, error) {

	return getProperty[map[string]string](c,
		"metadata",
	)

}

func (c *Client) Album() (string, error) {
	return getProperty[string](c, "metadata/by-key/album")
}

func (c *Client) Filename() (string, error) {
	return getProperty[string](c, "filename")
}

func (c *Client) Path() (string, error) {
	return getProperty[string](c, "path")
}

func (c *Client) PlaybackTime() (time.Duration, error) {

	value, err := getProperty[float64](c, "playback-time")
	if err != nil {
		return 0, err
	}

	return time.Duration(value * float64(time.Second)), nil

}

func (c *Client) Duration() (time.Duration, error) {
	value, err := getProperty[float64](c, "duration")
	if err != nil {
		return 0, err
	}

	return time.Duration(value * float64(time.Second)), nil
}

func (c *Client) Seek(offset time.Duration, absolute bool) error {
	mode := "relative+exact"
	if absolute {
		mode = "absolute+exact"
	}
	_, err := c.request("seek", offset.Seconds(), mode)
	return err
}

type Chapter struct {
	Title string
	Time  float64
}

func (c *Client) Chapters() ([]Chapter, error) {
	return getProperty[[]Chapter](c, "chapter-list")
}

func (c *Client) SetSpeed(speed float64) error {
	return c.setProperty("speed", speed)
}

func (c *Client) SetAudioLeveling(level int) error {
	const label = "@dj-morsecode-leveling"
	var err error
	switch level {
	case 0:
		_, err = c.request("af", "remove", label)
	case 1:
		_, err = c.request("af", "add", label+":lavfi=[dynaudnorm=f=150:g=5:m=2:p=0.90]")
	case 2:
		_, err = c.request("af", "add", label+":lavfi=[dynaudnorm=f=150:g=5:m=4:p=0.90]")
	default:
		return fmt.Errorf("invalid audio leveling strength")
	}
	return err
}

type AudioDevice struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (c *Client) AudioDevices() ([]AudioDevice, error) {
	return getProperty[[]AudioDevice](c, "audio-device-list")
}

func (c *Client) SetAudioDevice(name string) error {
	return c.setProperty("audio-device", name)
}
