package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"
)

type liveBroadcastAttempt struct {
	cancel   context.CancelFunc
	accepted <-chan error
	result   <-chan error
	writer   *liveBroadcastWriter
}

func (a *liveBroadcastAttempt) stop() {
	a.cancel()
	if a.result != nil {
		<-a.result
		a.result = nil
	}
}

type liveBroadcastWriter struct {
	io.Writer
	failed    atomic.Bool
	lastWrite atomic.Int64
}

func (w *liveBroadcastWriter) Write(p []byte) (int, error) {
	n, err := w.Writer.Write(p)
	if err != nil {
		w.failed.Store(true)
	}
	if n > 0 {
		w.lastWrite.Store(time.Now().UnixNano())
	}
	return n, err
}

func startBroadcastAttempt(ctx context.Context, address *url.URL, destination broadcastDestination, password, ffmpeg string,
	captureArgs []string, mic *liveMicControls, mixer *liveProgramMixer, record *broadcastRecording) (*liveBroadcastAttempt, error) {
	ctx, cancel := context.WithCancel(ctx)
	source, err := openBroadcastSource(ctx, address, destination.Username, password, -1)
	if err != nil {
		cancel()
		return nil, err
	}
	accepted := make(chan error, 1)
	if source.status == http.StatusContinue {
		go func() {
			_ = source.conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			reply, err := http.ReadResponse(source.reader, source.request)
			if err != nil || reply.StatusCode < 200 || reply.StatusCode >= 300 {
				accepted <- fmt.Errorf("broadcast server did not confirm the live source")
				return
			}
			_ = source.conn.SetReadDeadline(time.Time{})
			accepted <- nil
		}()
	} else {
		accepted <- nil
	}
	output := &liveBroadcastWriter{Writer: deadlineBroadcastWriter{source.conn}}
	output.lastWrite.Store(time.Now().UnixNano())
	result := make(chan error, 1)
	go func() {
		err := streamLiveMic(ctx, ffmpeg, captureArgs, mic, mixer, output, record)
		source.close()
		result <- err
	}()
	return &liveBroadcastAttempt{cancel: cancel, accepted: accepted, result: result, writer: output}, nil
}
