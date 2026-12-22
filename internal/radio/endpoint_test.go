package radio

import (
	"slices"
	"testing"
)

func TestEndpointPreferencePreservesFallbackOrder(t *testing.T) {
	station := Station{
		StreamURL: "primary", BackupURLs: []string{"first", "second", "last"},
		EndpointMetadata: map[string]EndpointMetadata{
			"primary": {Codec: "mp3", BitrateKbps: 128},
			"first":   {Codec: "aac", BitrateKbps: 64},
			"second":  {Codec: "aac", BitrateKbps: 96},
		},
	}
	for _, test := range []struct {
		preference StreamPreference
		want       []string
	}{
		{StreamPreference{}, []string{"primary", "first", "second", "last"}},
		{StreamPreference{Codec: "AAC", BitrateKbps: 100}, []string{"second", "primary", "first", "last"}},
		{StreamPreference{BitrateKbps: 65}, []string{"first", "primary", "second", "last"}},
		{StreamPreference{Codec: "opus"}, []string{"primary", "first", "second", "last"}},
	} {
		if got := station.Endpoints(test.preference); !slices.Equal(got, test.want) {
			t.Errorf("preference %+v: got %v, want %v", test.preference, got, test.want)
		}
	}
}
