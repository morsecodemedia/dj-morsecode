package main

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"os/exec"
	"time"
)

func broadcastPreflight(ctx context.Context, args []string, out io.Writer) error {
	if len(args) != 1 && (len(args) != 2 || args[1] != "--connect") {
		return fmt.Errorf("use broadcast-preflight DESTINATION.json [--connect]")
	}
	_, address, err := readBroadcastDestination(args[0])
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-v", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo", "-t", "0.1", "-c:a", "libopus", "-f", "ogg", "pipe:1")
	cmd.Env = broadcastEncoderEnvironment()
	cmd.Stdout = io.Discard
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("FFmpeg could not encode a local Ogg Opus test")
	}
	fmt.Fprintln(out, "Ogg Opus encoder passed.")
	if len(args) == 1 {
		return nil
	}
	port := address.Port()
	if port == "" {
		port = "80"
		if address.Scheme == "https" {
			port = "443"
		}
	}
	host := net.JoinHostPort(address.Hostname(), port)
	var conn net.Conn
	if address.Scheme == "https" {
		dialer := tls.Dialer{Config: &tls.Config{MinVersion: tls.VersionTLS12, ServerName: address.Hostname()}}
		conn, err = dialer.DialContext(ctx, "tcp", host)
	} else {
		var dialer net.Dialer
		conn, err = dialer.DialContext(ctx, "tcp", host)
	}
	if err != nil {
		return fmt.Errorf("could not connect to the configured broadcast host")
	}
	_ = conn.Close()
	_, err = fmt.Fprintln(out, "Connection passed. Source authentication is checked when you go on air.")
	return err
}
