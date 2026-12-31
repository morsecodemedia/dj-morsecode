package library

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const audiobookManifestName = "audiobook.parts.json"

type audiobookManifest struct {
	Parts []string
}

func AudiobookPartOrder(directory string) (map[string]int, error) {
	path := filepath.Join(directory, audiobookManifestName)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 32<<10 {
		return nil, fmt.Errorf("invalid audiobook parts manifest")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	decoder := json.NewDecoder(io.LimitReader(f, 32<<10))
	var manifest audiobookManifest
	if err := decoder.Decode(&manifest); err != nil {
		return nil, err
	}
	if decoder.Decode(new(any)) != io.EOF || len(manifest.Parts) == 0 || len(manifest.Parts) > 1000 {
		return nil, fmt.Errorf("choose 1–1000 audiobook parts")
	}
	order := make(map[string]int, len(manifest.Parts))
	for i, name := range manifest.Parts {
		if !filepath.IsLocal(name) || filepath.Base(name) != name || strings.Contains(name, "\\") || !isAudioFile(name) || order[name] != 0 {
			return nil, fmt.Errorf("audiobook parts must be unique audio filenames beside the manifest")
		}
		info, err := os.Lstat(filepath.Join(directory, name))
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("a listed audiobook part is unavailable")
		}
		order[name] = i + 1
	}
	return order, nil
}
