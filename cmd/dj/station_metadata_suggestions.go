package main

import (
	"fmt"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/morsecodemedia/dj-morsecode/internal/radio"
	"github.com/morsecodemedia/dj-morsecode/internal/remote"
)

type stationMetadataSuggestions struct {
	Homepage, Backup                         string
	Label                                    radio.EndpointMetadata
	CodecSource, BitrateSource, BackupSource string
}

func suggestStationMetadata(homepage string, header http.Header, result *directoryStation) stationMetadataSuggestions {
	var s stationMetadataSuggestions
	if homepage == "" {
		if address, err := remote.URL(header.Get("Icy-Url"), nil); err == nil {
			s.Homepage = address.String()
		}
	}
	contentType, _, _ := mime.ParseMediaType(header.Get("Content-Type"))
	s.Label.Codec = map[string]string{
		"audio/mpeg": "mp3", "audio/aac": "aac", "audio/aacp": "aac", "audio/flac": "flac",
		"audio/ogg": "ogg", "application/ogg": "ogg", "audio/opus": "opus",
	}[contentType]
	if s.Label.Codec != "" {
		s.CodecSource = "HTTP Content-Type"
	}
	if rate, _ := strconv.Atoi(strings.TrimSpace(header.Get("Icy-Br"))); rate > 0 && rate <= 10000 {
		s.Label.BitrateKbps, s.BitrateSource = rate, "ICY bitrate"
	}
	if result != nil {
		if s.Label.Codec == "" && result.Codec != "" {
			s.Label.Codec, s.CodecSource = cleanStationName(result.Codec), result.Source
		}
		if s.Label.BitrateKbps == 0 && result.Bitrate > 0 && result.Bitrate <= 10000 {
			s.Label.BitrateKbps, s.BitrateSource = result.Bitrate, result.Source
		}
		s.Backup, s.BackupSource = result.SuggestedBackup, result.Source
	}
	return s
}

func (d stationImportDraft) metadataRows() []string {
	var rows []string
	s := d.Metadata
	if s.Homepage != "" {
		action := "h accept"
		if d.Proposal.Homepage == s.Homepage {
			action = "accepted"
		}
		rows = append(rows, "Homepage (ICY URL) • "+action+" • "+s.Homepage)
	}
	current := d.Proposal.EndpointMetadata[d.Proposal.StreamURL]
	if s.Label.Codec != "" {
		action := "l accept"
		if current.Codec != "" {
			action = "accepted"
		}
		rows = append(rows, fmt.Sprintf("Codec  %s [%s] • %s", s.Label.Codec, s.CodecSource, action))
	}
	if s.Label.BitrateKbps > 0 {
		action := "i accept"
		if current.BitrateKbps > 0 {
			action = "accepted"
		}
		rows = append(rows, fmt.Sprintf("Bitrate  %d kbps [%s] • %s", s.Label.BitrateKbps, s.BitrateSource, action))
	}
	if s.Backup != "" {
		action := "b accept"
		if len(d.Proposal.BackupURLs) > 0 {
			action = "accepted"
		}
		rows = append(rows, "Possible backup ("+s.BackupSource+" name and host match) • "+action+" • "+s.Backup)
	}
	return rows
}

func (d *stationImportDraft) toggleMetadata(key string) {
	s := d.Metadata
	switch key {
	case "h":
		if s.Homepage == "" {
			return
		}
		if d.Proposal.Homepage == s.Homepage {
			d.Proposal.Homepage = ""
		} else {
			d.Proposal.Homepage = s.Homepage
		}
	case "l", "i":
		label := d.Proposal.EndpointMetadata[d.Proposal.StreamURL]
		if key == "l" && s.Label.Codec != "" {
			if label.Codec == "" {
				label.Codec = s.Label.Codec
			} else {
				label.Codec = ""
			}
		}
		if key == "i" && s.Label.BitrateKbps > 0 {
			if label.BitrateKbps == 0 {
				label.BitrateKbps = s.Label.BitrateKbps
			} else {
				label.BitrateKbps = 0
			}
		}
		if label == (radio.EndpointMetadata{}) {
			d.Proposal.EndpointMetadata = nil
		} else {
			d.Proposal.EndpointMetadata = map[string]radio.EndpointMetadata{d.Proposal.StreamURL: label}
		}
	case "b":
		if s.Backup == "" {
			return
		}
		if len(d.Proposal.BackupURLs) > 0 {
			d.Proposal.BackupURLs = nil
		} else {
			d.Proposal.BackupURLs = []string{s.Backup}
		}
	}
}

func (d stationImportDraft) metadataEvidence(fields map[string][]radio.FieldEvidence) {
	s := d.Metadata
	if s.Homepage != "" && d.Proposal.Homepage == s.Homepage {
		fields["homepage"] = []radio.FieldEvidence{{Value: s.Homepage, Source: "ICY URL"}}
	}
	if label, ok := d.Proposal.EndpointMetadata[d.Proposal.StreamURL]; ok {
		if label.Codec != "" {
			fields["codec"] = []radio.FieldEvidence{{Value: label.Codec, Source: s.CodecSource}}
		}
		if label.BitrateKbps > 0 {
			fields["bitrate"] = []radio.FieldEvidence{{Value: strconv.Itoa(label.BitrateKbps), Source: s.BitrateSource}}
		}
	}
	if len(d.Proposal.BackupURLs) > 0 {
		fields["backup_urls"] = []radio.FieldEvidence{{Value: s.Backup, Source: s.BackupSource, Text: "Directory name and stream host match"}}
	}
}
