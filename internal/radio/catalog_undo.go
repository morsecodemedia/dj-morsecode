package radio

import (
	"bytes"
	"encoding/json"
	"errors"
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
)

type catalogUndo struct {
	Before, After []byte
}

type CatalogRollback struct {
	path string
	undo catalogUndo
}

func (c *Catalog) ReviewRollback() (CatalogRollback, error) {
	var rollback CatalogRollback
	data, err := os.ReadFile(c.path + ".undo")
	if err != nil {
		return rollback, err
	}
	if err := json.Unmarshal(data, &rollback.undo); err != nil {
		return rollback, err
	}
	if !bytes.Equal(c.original, rollback.undo.After) {
		return rollback, errors.New("the station catalog changed after the last saved operation")
	}
	rollback.path = c.path
	return rollback, nil
}

func (r CatalogRollback) StationsBefore() ([]Station, error) {
	c, err := decodeCatalog(r.path, builtinStations, r.undo.Before)
	if err != nil {
		return nil, err
	}
	return c.Stations(), nil
}

func (r CatalogRollback) Apply() error {
	unlock, err := lockCatalog(r.path)
	if err != nil {
		return err
	}
	defer unlock()
	current, err := os.ReadFile(r.path)
	if err != nil {
		return err
	}
	if !bytes.Equal(current, r.undo.After) {
		return errors.New("station catalog changed during rollback review")
	}
	before := r.undo.Before
	if len(before) == 0 {
		before = []byte("[]\n")
	}
	if err := writeCatalogFile(r.path, before); err != nil {
		return err
	}
	_ = recordCatalogChange(r.path, "Catalog undo", current, before)
	return nil
}

func lockCatalog(path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	for {
		err = unix.Flock(int(file.Fd()), unix.LOCK_EX)
		if !errors.Is(err, unix.EINTR) {
			break
		}
	}
	if err != nil {
		file.Close()
		return nil, err
	}
	return func() { _ = file.Close() }, nil
}
