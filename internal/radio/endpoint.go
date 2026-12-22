package radio

import (
	"fmt"
	"strconv"
	"strings"
)

type EndpointMetadata struct {
	Codec       string `json:"codec,omitempty"`
	BitrateKbps int    `json:"bitrate_kbps,omitempty"`
}

type StreamPreference struct {
	Codec       string
	BitrateKbps int
}

func ParseStreamPreference(codec, bitrate string) (StreamPreference, error) {
	preference := StreamPreference{Codec: strings.TrimSpace(codec)}
	if bitrate = strings.TrimSpace(bitrate); bitrate != "" {
		kbps, err := strconv.Atoi(bitrate)
		if err != nil || kbps <= 0 {
			return preference, fmt.Errorf("DJ_RADIO_BITRATE must be a positive bitrate in kbps")
		}
		preference.BitrateKbps = kbps
	}
	return preference, nil
}

// Endpoints promotes one preferred endpoint and leaves the other fallback positions in order.
func (s Station) Endpoints(preference StreamPreference) []string {
	endpoints := append([]string{s.StreamURL}, s.BackupURLs...)
	if preference.Codec == "" && preference.BitrateKbps <= 0 {
		return endpoints
	}
	best, distance := -1, 0
	for i, address := range endpoints {
		label, exists := s.EndpointMetadata[address]
		if !exists || (preference.Codec != "" && !strings.EqualFold(preference.Codec, strings.TrimSpace(label.Codec))) {
			continue
		}
		delta := 0
		if preference.BitrateKbps > 0 {
			if label.BitrateKbps <= 0 {
				continue
			}
			delta = max(label.BitrateKbps, preference.BitrateKbps) - min(label.BitrateKbps, preference.BitrateKbps)
		}
		if best == -1 || delta < distance {
			best, distance = i, delta
		}
	}
	if best > 0 {
		preferred := endpoints[best]
		copy(endpoints[1:best+1], endpoints[:best])
		endpoints[0] = preferred
	}
	return endpoints
}
