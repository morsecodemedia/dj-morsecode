package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

const broadcastPasswordEnv = "DJ_MORSECODE_BROADCAST_PASSWORD"

type broadcastDestination struct {
	URL, Username string
}

func readBroadcastDestination(path string) (broadcastDestination, *url.URL, error) {
	destination, err := readOfflineAuditFile[broadcastDestination](path, 16<<10)
	if err != nil {
		return destination, nil, err
	}
	return validateBroadcastDestination(destination)
}

func validateBroadcastDestination(destination broadcastDestination) (broadcastDestination, *url.URL, error) {
	address, err := remote.URL(destination.URL, nil)
	if err != nil || address.Path == "" || address.Path == "/" || address.RawQuery != "" ||
		address.ForceQuery || strings.Contains(destination.URL, "#") ||
		strings.HasPrefix(address.Path, "/admin/") || strings.ContainsAny(address.Path, "\r\n") {
		return destination, nil, fmt.Errorf("choose a source mount URL without credentials, query parameters, or fragments")
	}
	host := address.Hostname()
	ip := net.ParseIP(host)
	if address.Scheme != "https" && !strings.EqualFold(host, "localhost") && (ip == nil || !ip.IsLoopback()) {
		return destination, nil, fmt.Errorf("use HTTPS for a non-loopback broadcast destination")
	}
	if destination.Username == "" {
		destination.Username = "source"
	}
	if len(destination.Username) > 100 || strings.ContainsAny(destination.Username, ":\r\n") {
		return destination, nil, fmt.Errorf("invalid broadcast source username")
	}
	return destination, address, nil
}

func publishPrerecordedBroadcast(ctx context.Context, files []string, in io.Reader, out io.Writer) error {
	settings, address, err := readBroadcastDestination(files[0])
	if err != nil {
		return err
	}
	if len(files) == 1 {
		_, err = fmt.Fprintf(out, "Configured Ogg Opus source mount %s%s. Preview complete.\n", address.Host, address.EscapedPath())
		return err
	}
	password := providerCredential("broadcast")
	if password == "" || len(password) > 4096 {
		return fmt.Errorf("set DJ_MORSECODE_BROADCAST_PASSWORD for the source mount")
	}
	rundown, err := readOfflineAuditFile[broadcastRundown](files[1], 256<<10)
	if err != nil {
		return err
	}
	for _, segment := range rundown.Segments {
		if segment.Kind == "live" {
			return fmt.Errorf("this broadcast command requires a fully prerecorded rundown")
		}
	}
	if err := validateBroadcastPublicTitle(rundown.PublicTitle); err != nil {
		return err
	}
	if rundown.PublicTitle != "" {
		fmt.Fprintf(out, "Public on-air title %q\n", rundown.PublicTitle)
	}
	fmt.Fprintf(out, "Send approved prerecorded audio to %s%s?\n", address.Host, address.EscapedPath())
	ok, err := confirmTransfer(in, out)
	if err != nil || !ok {
		return err
	}
	dir, err := os.MkdirTemp("", "dj-broadcast-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	encoded, err := prepareBroadcastAudio(ctx, rundown, filepath.Dir(files[1]), dir, out)
	if err != nil {
		return err
	}
	return sendPreparedBroadcast(ctx, address, settings.Username, password, encoded, time.Duration(rundown.SlotSeconds)*time.Second, out)
}

func prepareBroadcastAudio(ctx context.Context, rundown broadcastRundown, root, dir string, out io.Writer) (string, error) {
	wav := filepath.Join(dir, "rundown.wav")
	if err := renderBroadcastRundown(ctx, rundown, root, wav, out); err != nil {
		return "", err
	}
	defer os.Remove(wav)
	encoded := filepath.Join(dir, "rundown.ogg")
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return "", fmt.Errorf("install ffmpeg to encode the broadcast")
	}
	args := []string{"-nostdin", "-loglevel", "error", "-protocol_whitelist", "file", "-i", wav}
	args = append(args, broadcastTitleArgs(rundown.PublicTitle)...)
	args = append(args, "-map", "0:a:0", "-c:a", "libopus", "-b:a", "96k", "-vbr", "off", encoded)
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	cmd.Env = broadcastEncoderEnvironment()
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("could not encode the broadcast as Ogg Opus")
	}
	return encoded, nil
}

func withBroadcastMount(address *url.URL, work func() error) error {
	lockPath, err := appConfigPath(fmt.Sprintf("broadcast-%x", sha256.Sum256([]byte(address.String()))))
	if err != nil {
		return err
	}
	entered := false
	err = tryStateLock(lockPath, func() error {
		entered = true
		return work()
	})
	if !entered && err == nil {
		return fmt.Errorf("this source mount is already in use by DJ MorseCode")
	}
	return err
}

func sendPreparedBroadcast(ctx context.Context, address *url.URL, username, password, path string, duration time.Duration, out io.Writer) error {
	return withBroadcastMount(address, func() error {
		file, err := os.Open(path)
		if err != nil {
			return err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
			return fmt.Errorf("prepared broadcast audio is unavailable")
		}
		ctx, cancel := context.WithTimeout(ctx, duration+30*time.Second)
		defer cancel()
		paced := &pacedBroadcastReader{Reader: file, Context: ctx, Duration: duration, Size: info.Size()}
		return sendBroadcastSource(ctx, address, username, password, paced, info.Size(), out)
	})
}

type pacedBroadcastReader struct {
	io.Reader
	Context      context.Context
	Duration     time.Duration
	Size, Offset int64
	Started      time.Time
}

func (r *pacedBroadcastReader) Read(p []byte) (int, error) {
	if r.Started.IsZero() {
		r.Started = time.Now()
	}
	// Keep roughly one small packet ahead. Pace by the CBR file's
	// fraction sent, using floating point to avoid a duration overflow.
	delay := time.Until(r.Started.Add(time.Duration(float64(r.Duration) * float64(r.Offset) / float64(r.Size))))
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-r.Context.Done():
			return 0, r.Context.Err()
		case <-timer.C:
		}
	}
	n, err := r.Reader.Read(p[:min(len(p), 4096)])
	r.Offset += int64(n)
	return n, err
}

func sendBroadcastSource(ctx context.Context, address *url.URL, user, password string, body io.Reader, length int64, out io.Writer) error {
	if length <= 0 {
		return fmt.Errorf("broadcast audio is empty")
	}
	source, err := openBroadcastSource(ctx, address, user, password, length)
	if err != nil {
		return err
	}
	defer source.close()
	conn, reader, req := source.conn, source.reader, source.request
	outgoing := deadlineBroadcastWriter{Conn: conn}
	if _, err := io.CopyN(outgoing, body, length); err != nil {
		return errBroadcastSourceInterrupted
	}
	if source.status == http.StatusContinue {
		if err := conn.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return fmt.Errorf("could not set broadcast completion deadline")
		}
		reply, err := http.ReadResponse(reader, req)
		if err != nil {
			return fmt.Errorf("broadcast mount did not confirm completion")
		}
		if reply.StatusCode < 200 || reply.StatusCode >= 300 {
			return fmt.Errorf("broadcast mount rejected the source with HTTP %d", reply.StatusCode)
		}
	}
	_, err = fmt.Fprintln(out, "Broadcast source completed.")
	return err
}

type broadcastSource struct {
	conn    net.Conn
	reader  *bufio.Reader
	request *http.Request
	status  int
	close   func()
}

func openBroadcastSource(ctx context.Context, address *url.URL, user, password string, length int64) (broadcastSource, error) {
	port := address.Port()
	if port == "" {
		port = "80"
		if address.Scheme == "https" {
			port = "443"
		}
	}
	host := net.JoinHostPort(address.Hostname(), port)
	dialer := &net.Dialer{Timeout: 10 * time.Second}
	connect, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var conn net.Conn
	var err error
	if address.Scheme == "https" {
		tlsDialer := &tls.Dialer{NetDialer: dialer, Config: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: address.Hostname()}}
		conn, err = tlsDialer.DialContext(connect, "tcp", host)
	} else {
		conn, err = dialer.DialContext(connect, "tcp", host)
	}
	if err != nil {
		return broadcastSource{}, fmt.Errorf("broadcast source connection failed")
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	closeSource := func() { stop(); _ = conn.Close() }
	success := false
	defer func() {
		if !success {
			closeSource()
		}
	}()

	// A source server can acknowledge an ongoing upload before reading the
	// whole file. Keep the write side open independently of that response.
	req, err := http.NewRequest(http.MethodPut, address.String(), nil)
	if err != nil {
		return broadcastSource{}, fmt.Errorf("invalid broadcast mount")
	}
	req.SetBasicAuth(user, password)
	if length > 0 {
		req.Header.Set("Content-Length", fmt.Sprint(length))
	}
	req.Header.Set("Content-Type", "audio/ogg")
	req.Header.Set("Ice-Public", "0")
	req.Header.Set("Expect", "100-continue")
	req.Header.Set("Connection", "close")
	if err := conn.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return broadcastSource{}, fmt.Errorf("could not set broadcast handshake deadline")
	}
	if _, err := fmt.Fprintf(conn, "PUT %s HTTP/1.1\r\nHost: %s\r\n", address.RequestURI(), address.Host); err != nil {
		return broadcastSource{}, fmt.Errorf("could not contact the source mount")
	}
	if err := req.Header.Write(conn); err != nil {
		return broadcastSource{}, fmt.Errorf("could not contact the source mount")
	}
	if _, err := io.WriteString(conn, "\r\n"); err != nil {
		return broadcastSource{}, fmt.Errorf("could not contact the source mount")
	}
	reader := bufio.NewReader(io.LimitReader(conn, 64<<10))
	reply, err := http.ReadResponse(reader, req)
	if err != nil {
		return broadcastSource{}, fmt.Errorf("broadcast mount did not acknowledge the source")
	}
	if reply.StatusCode != http.StatusContinue && (reply.StatusCode < 200 || reply.StatusCode >= 300) {
		return broadcastSource{}, fmt.Errorf("broadcast mount rejected the source with HTTP %d", reply.StatusCode)
	}
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		return broadcastSource{}, fmt.Errorf("could not set broadcast read deadline")
	}
	success = true
	return broadcastSource{conn, reader, req, reply.StatusCode, closeSource}, nil
}

type deadlineBroadcastWriter struct {
	net.Conn
}

func (w deadlineBroadcastWriter) Write(p []byte) (int, error) {
	if err := w.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return 0, err
	}
	return w.Conn.Write(p)
}

func broadcastEncoderEnvironment() []string {
	return slices.DeleteFunc(os.Environ(), func(value string) bool {
		return strings.HasPrefix(value, broadcastPasswordEnv+"=")
	})
}
