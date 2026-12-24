package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"

	"golang.org/x/sys/unix"
)

var errStateChanged = errors.New("state changed in another instance")

func withStateLock(path string, update func() error) error {
	return withFileLock(path+".lock", update)
}

func withFileLock(path string, update func() error) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer file.Close()
	for {
		err = unix.Flock(int(file.Fd()), unix.LOCK_EX)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err != nil {
		return err
	}
	return update()
}

func saveReviewedPreference[T any](path string, read func() (T, error), previous, next T) error {
	return withStateLock(path, func() error {
		current, err := read()
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(current, previous) {
			return errors.New("settings changed in another instance; restart to load them")
		}
		return saveStateJSON(path, next)
	})
}
