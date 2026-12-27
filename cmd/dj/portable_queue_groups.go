package main

import (
	"crypto/rand"
	"strconv"

	"github.com/morsecodemedia/dj-morsecode/internal/source"
)

func exportPortableQueue(items []source.MediaItem) []source.MediaItem {
	return mapPortableQueue(items, portableItem, strconv.Itoa)
}

func restorePortableQueue(items []source.MediaItem, restore func(source.MediaItem) source.MediaItem) []source.MediaItem {
	return mapPortableQueue(items, restore, func(int) string { return rand.Text() })
}

func mapPortableQueue(items []source.MediaItem, convert func(source.MediaItem) source.MediaItem, groupID func(int) string) []source.MediaItem {
	var result []source.MediaItem
	var prior, group string
	count := 0
	for _, item := range items {
		if item.QueueGroup != prior {
			prior, group = item.QueueGroup, ""
			if prior != "" && len(prior) <= 80 {
				count++
				group = groupID(count)
			}
		}
		if transformed := convert(item); transformed.Valid() {
			transformed.QueueGroup = group
			result = append(result, transformed)
		}
	}
	return result
}
