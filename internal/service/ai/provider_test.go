package ai

import (
	"context"
	"errors"
	"fmt"
	"github.com/XingfenD/tag_file/pkg/vlm"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The wire protocol, auth, timeout and JSON-mode behaviour lives in
// pkg/vlm. What these tests pin is the service layer's adapter: the Chinese
// wording the task log and review queue show, and the refine-switch mapping
// onto the transport's JSON policy.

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
			_, err := c.new(srv.URL, "").Recognize(context.Background(), "p", [][]byte{{1}})
			if err == nil || !strings.Contains(err.Error(), c.label) {
				t.Errorf("empty model error = %v, want an error naming %q", err, c.label)
			}

			_, err = c.new("", "m").Recognize(context.Background(), "p", [][]byte{{1}})
			if err == nil || !strings.Contains(err.Error(), c.label) {
				t.Errorf("empty URL error = %v, want an error naming %q", err, c.label)
			}
		})
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("unconfigured clients contacted the server %d times, want 0", got)
	}
}

// TestProviderClient_ErrorsStayMatchable pins that re-wording a failure does
// not cut callers off from the technical cause: every adapted sentinel and
// typed error must still answer errors.Is / errors.As.
func TestProviderClient_ErrorsStayMatchable(t *testing.T) {
	client := buildClient(EndpointConfig{Provider: ProviderOllama, URL: "http://example.invalid", Model: ""}, vlm.JSONModeAlways)

	if _, err := client.Recognize(context.Background(), "p", nil); !errors.Is(err, vlm.ErrMissingModel) {
		t.Errorf("missing model error = %v, want errors.Is(err, vlm.ErrMissingModel)", err)
	}

	client = buildClient(EndpointConfig{Provider: ProviderOllama, URL: "", Model: "m"}, vlm.JSONModeAlways)
	if _, err := client.Recognize(context.Background(), "p", nil); !errors.Is(err, vlm.ErrMissingBaseURL) {
		t.Errorf("missing base URL error = %v, want errors.Is(err, vlm.ErrMissingBaseURL)", err)
	}

	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, "upstream down")
	}))
	defer failSrv.Close()

	_, err := buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: failSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	var statusErr *vlm.HTTPStatusError
	if !errors.As(err, &statusErr) || statusErr.StatusCode != http.StatusBadGateway {
		t.Errorf("status error = %v, want errors.As to reach *vlm.HTTPStatusError with status %d", err, http.StatusBadGateway)
	}

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[]}`)
	}))
	defer emptySrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: emptySrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	if !errors.Is(err, vlm.ErrEmptyResponse) {
		t.Errorf("empty answer error = %v, want errors.Is(err, vlm.ErrEmptyResponse)", err)
	}

	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "not json at all")
	}))
	defer htmlSrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: htmlSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	var decodeErr *vlm.DecodeError
	if !errors.As(err, &decodeErr) {
		t.Errorf("decode error = %v, want errors.As to reach *vlm.DecodeError", err)
	}

	closedSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	closedURL := closedSrv.URL
	closedSrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOllama, URL: closedURL, Model: "m"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	var opErr *vlm.OpError
	if !errors.As(err, &opErr) || opErr.Op != vlm.OpSend {
		t.Errorf("transport error = %v, want errors.As to reach *vlm.OpError with op %q", err, vlm.OpSend)
	}
}

func TestProviderClient_WordsHTTPAndParseFailures(t *testing.T) {
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "boom")
	}))
	defer failSrv.Close()

	client := buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: failSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways)
	content, err := client.Recognize(context.Background(), "p", [][]byte{{1}})
	if err == nil {
		t.Fatalf("Recognize on a 500 answered %q, want an error", content)
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error %q, want it to report the failing status code", err)
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Errorf("error %q, want the upstream body quoted", err)
	}

	htmlSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "not json at all")
	}))
	defer htmlSrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: htmlSrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", [][]byte{{1}})
	if err == nil {
		t.Fatal("Recognize on a non-JSON 200 returned no error")
	}
	if !strings.Contains(err.Error(), "not json at all") {
		t.Errorf("error %q, want the offending body quoted", err)
	}

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"choices":[]}`)
	}))
	defer emptySrv.Close()

	_, err = buildClient(EndpointConfig{Provider: ProviderOpenAI, URL: emptySrv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(context.Background(), "p", nil)
	if err == nil {
		t.Error("empty answer must return an error")
	}
}

func TestProviderClient_DeadlineStaysAttributable(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	_, err := buildClient(EndpointConfig{Provider: ProviderAnthropic, URL: srv.URL, Model: "m", APIKey: "k"}, vlm.JSONModeAlways).Recognize(ctx, "p", [][]byte{{1}})
	if err == nil {
		t.Fatal("Recognize against a silent server returned no error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error %v does not report the deadline that was exceeded", err)
	}
}

// visionEndpoint/refineEndpoint are the ONLY per-stage field-mapping sites.
func TestEndpointMapping(t *testing.T) {
	s := Settings{
		Provider:  ProviderOpenAI,
		OllamaURL: "ou", OllamaModel: "om",
		OpenAIURL: "osu", OpenAIModel: "osm", OpenAIAPIKey: "osk",
		AnthropicURL: "anu", AnthropicModel: "anm", AnthropicAPIKey: "ank",
		RefineProvider:  ProviderAnthropic,
		RefineOllamaURL: "rou", RefineOllamaModel: "rom",
		RefineOpenAIURL: "rosu", RefineOpenAIModel: "rosm", RefineOpenAIAPIKey: "rosk",
		RefineAnthropicURL: "ranu", RefineAnthropicModel: "ranm", RefineAnthropicAPIKey: "rank",
	}

	cases := []struct {
		provider                          string
		url, model, key                   string
		refineURL, refineModel, refineKey string
	}{
		{ProviderOllama, "ou", "om", "", "rou", "rom", ""},
		{ProviderOpenAI, "osu", "osm", "osk", "rosu", "rosm", "rosk"},
		{ProviderAnthropic, "anu", "anm", "ank", "ranu", "ranm", "rank"},
	}
	for _, c := range cases {
		s.Provider = c.provider
		v := s.visionEndpoint()
		if v.Provider != c.provider || v.URL != c.url || v.Model != c.model || v.APIKey != c.key {
			t.Errorf("visionEndpoint(%q) = %+v, want url=%q model=%q key=%q", c.provider, v, c.url, c.model, c.key)
		}
		s.RefineProvider = c.provider
		r := s.refineEndpoint()
		if r.Provider != c.provider || r.URL != c.refineURL || r.Model != c.refineModel || r.APIKey != c.refineKey {
			t.Errorf("refineEndpoint(%q) = %+v, want url=%q model=%q key=%q", c.provider, r, c.refineURL, c.refineModel, c.refineKey)
		}
	}
}

func TestCheckEndpointEmptyModel(t *testing.T) {
	for _, p := range []string{ProviderOllama, ProviderOpenAI, ProviderAnthropic} {
		err := checkEndpoint(EndpointConfig{Provider: p, URL: "u"})
		if err == nil || !strings.Contains(err.Error(), providerLabel(p)) {
			t.Errorf("checkEndpoint(%s) = %v, want an error naming the provider", p, err)
		}
		if err := checkEndpoint(EndpointConfig{Provider: p, URL: "u", Model: "m"}); err != nil {
			t.Errorf("configured model for %s = %v, want nil", p, err)
		}
	}

	// The refine stage names the refine endpoint in its error, matching the
	// wording the review pipeline surfaces.
	s := Settings{RefineProvider: ProviderOpenAI}
	if err := checkEndpoint(s.refineEndpoint()); err == nil {
		t.Error("refine endpoint with an empty model must return an error")
	}
}

// The refine switch maps to the transport policy: off means always JSON,
// on means JSON only for the stage-two text calls.
func TestVisionJSONModeFollowsRefineSwitch(t *testing.T) {
	if got := visionJSONMode(Settings{RefineProvider: RefineOff}); got != vlm.JSONModeAlways {
		t.Errorf("visionJSONMode(refine off) = %v, want JSONModeAlways", got)
	}
	if got := visionJSONMode(Settings{RefineProvider: ProviderOllama}); got != vlm.JSONModeTextOnly {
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

	s := Settings{Provider: "bogus", OllamaURL: "ou", OllamaModel: "om", OpenAIURL: "osu", OpenAIModel: "osm"}
	if v := s.visionEndpoint(); v.Provider != ProviderOllama || v.URL != "ou" || v.Model != "om" {
		t.Errorf("visionEndpoint(bogus) = %+v, want the Ollama fields", v)
	}
	s2 := Settings{RefineProvider: "bogus", RefineOllamaURL: "rou", RefineOllamaModel: "rom"}
	if r := s2.refineEndpoint(); r.Provider != ProviderOllama || r.URL != "rou" || r.Model != "rom" {
		t.Errorf("refineEndpoint(bogus) = %+v, want the Ollama fields", r)
	}
}
