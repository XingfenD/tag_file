package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

func TestProviderClients_MissingConfigWording(t *testing.T) {
	cases := []struct {
		label string
		new   func(baseURL, model string) VisionClient
	}{
		{"Ollama", func(u, m string) VisionClient {
			return buildClient(EndpointConfig{Provider: ProviderOllama, URL: u, Model: m}, vlm.JSONModeAlways)
		}},
		{"OpenAI", func(u, m string) VisionClient {
			return buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: u, Model: m, APIKey: "k"}, vlm.JSONModeAlways)
		}},
		{"Anthropic", func(u, m string) VisionClient {
			return buildClient(EndpointConfig{Provider: ProviderAnthropic, URL: u, Model: m, APIKey: "k"}, vlm.JSONModeAlways)
		}},
	}

	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
	}))
	defer srv.Close()

	for _, c := range cases {
		t.Run(c.label, func(t *testing.T) {
			_, err := c.new(srv.URL, "").Complete(context.Background(), "p", [][]byte{{1}})
			if err == nil || !strings.Contains(err.Error(), c.label) {
				t.Errorf("empty model error = %v, want an error naming %q", err, c.label)
			}

			_, err = c.new("", "m").Complete(context.Background(), "p", [][]byte{{1}})
			if err == nil || !strings.Contains(err.Error(), c.label) {
				t.Errorf("empty URL error = %v, want an error naming %q", err, c.label)
			}
		})
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("unconfigured clients contacted the server %d times, want 0", got)
	}
}

// The refine switch maps to the transport policy: off means always JSON,
// on means JSON only for the stage-two text calls.
func TestVisionJSONModeFollowsRefineSwitch(t *testing.T) {
	if got := visionJSONMode(Settings{Refine: StageConfig{Provider: RefineOff}}); got != vlm.JSONModeAlways {
		t.Errorf("visionJSONMode(refine off) = %v, want JSONModeAlways", got)
	}
	if got := visionJSONMode(Settings{Refine: StageConfig{Provider: ProviderOllama}}); got != vlm.JSONModeTextOnly {
		t.Errorf("visionJSONMode(refine on) = %v, want JSONModeTextOnly", got)
	}
}

// An unknown provider value lands on Ollama at every seam — the same fallback
// the closed read-side enum logs, mirrored here for hand-built Settings.
func TestUnknownProviderFallsBackToOllama(t *testing.T) {
	if got := providerLabel("bogus"); got != "Ollama" {
		t.Errorf("providerLabel(bogus) = %q, want Ollama", got)
	}
	err := checkEndpoint(EndpointConfig{Provider: "bogus", URL: "u"})
	if err == nil || !strings.Contains(err.Error(), "Ollama") {
		t.Errorf("checkEndpoint(bogus) = %v, want the Ollama label", err)
	}

	s := Settings{Vision: StageConfig{Provider: "bogus", Ollama: Endpoint{URL: "ou", Model: "om"}, OpenAI: Endpoint{URL: "osu", Model: "osm"}}}
	if v := s.visionEndpoint(); v.Provider != ProviderOllama || v.URL != "ou" || v.Model != "om" {
		t.Errorf("visionEndpoint(bogus) = %+v, want the Ollama fields", v)
	}
	s2 := Settings{Refine: StageConfig{Provider: "bogus", Ollama: Endpoint{URL: "rou", Model: "rom"}}}
	if r := s2.refineEndpoint(); r.Provider != ProviderOllama || r.URL != "rou" || r.Model != "rom" {
		t.Errorf("refineEndpoint(bogus) = %+v, want the Ollama fields", r)
	}
}
