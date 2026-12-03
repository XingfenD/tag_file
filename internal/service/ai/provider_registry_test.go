package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

// registryFake proves the registry is the single source: once a spec is
// registered, label/check/build all honor it with no other function touched.
type registryFake struct{}

func (registryFake) Recognize(context.Context, string, [][]byte) (string, error) {
	return "", nil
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
		want := fmt.Sprintf("未配置 %s 模型名, 请先在配置页填写", providerLabel(p))
		if err == nil || err.Error() != want {
			t.Errorf("checkEndpoint(%s) = %v, want %q", p, err, want)
		}
		if err := checkEndpoint(EndpointConfig{Provider: p, URL: "u", Model: "m"}); err != nil {
			t.Errorf("configured model for %s = %v, want nil", p, err)
		}
	}

	// The refine stage names the refine endpoint in its error, matching the
	// wording the review pipeline surfaces.
	s := Settings{RefineProvider: ProviderOpenAI}
	err := checkEndpoint(s.refineEndpoint())
	if err == nil || !strings.Contains(err.Error(), "未配置整理端点的 OpenAI 模型名") {
		t.Errorf("refine empty model = %v, want the 整理端点 wording", err)
	}
}

func TestBuildClientPerProvider(t *testing.T) {
	e := EndpointConfig{Provider: ProviderOllama, URL: "u", Model: "m"}
	if c, ok := buildClient(e, vlm.JSONModeAlways).(*providerClient); !ok || c.provider != "Ollama" {
		t.Errorf("ollama build = %T (%v), want a providerClient labelled Ollama", buildClient(e, vlm.JSONModeAlways), c)
	}
	e = EndpointConfig{Provider: ProviderAnthropic, URL: "u", Model: "m", APIKey: "k"}
	if c, ok := buildClient(e, vlm.JSONModeAlways).(*providerClient); !ok || c.provider != "Anthropic" {
		t.Errorf("anthropic build = %T (%v), want a providerClient labelled Anthropic", buildClient(e, vlm.JSONModeAlways), c)
	}
	e = EndpointConfig{Provider: ProviderOpenAI, URL: "u", Model: "m", APIKey: "k"}
	if c, ok := buildClient(e, vlm.JSONModeTextOnly).(*providerClient); !ok || c.provider != "OpenAI" {
		t.Errorf("openai build = %T (%v), want a providerClient labelled OpenAI", buildClient(e, vlm.JSONModeTextOnly), c)
	}

	// The refine switch maps to the transport policy: off means always JSON,
	// on means JSON only for the stage-two text calls.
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
	if c, ok := buildClient(EndpointConfig{Provider: "bogus", URL: "u", Model: "m"}, vlm.JSONModeAlways).(*providerClient); !ok || c.provider != "Ollama" {
		t.Error("buildClient(bogus) must fall back to the ollama client")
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

func TestRegistryIsSingleSource(t *testing.T) {
	prev, had := providerRegistry["zeta"]
	t.Cleanup(func() {
		if had {
			providerRegistry["zeta"] = prev
		} else {
			delete(providerRegistry, "zeta")
		}
	})
	providerRegistry["zeta"] = providerSpec{
		label:     "Zeta",
		newClient: func(EndpointConfig, vlm.JSONMode) VisionClient { return registryFake{} },
	}

	if got := providerLabel("zeta"); got != "Zeta" {
		t.Errorf("providerLabel(zeta) = %q, want Zeta", got)
	}
	err := checkEndpoint(EndpointConfig{Provider: "zeta", URL: "u"})
	if err == nil || !strings.Contains(err.Error(), "未配置 Zeta 模型名") {
		t.Errorf("checkEndpoint(zeta) = %v, want the Zeta label", err)
	}
	if _, ok := buildClient(EndpointConfig{Provider: "zeta", URL: "u", Model: "m"}, vlm.JSONModeAlways).(registryFake); !ok {
		t.Error("buildClient(zeta) must use the registered constructor")
	}
}

// TestOllamaClient_JSONModeReachesTransport pins that the registry hands the
// stage's JSON policy to the Ollama transport: with images attached, a text-only
// client must not ask for a JSON response format, while an always client still
// does.
func TestOllamaClient_JSONModeReachesTransport(t *testing.T) {
	cases := []struct {
		name       string
		mode       vlm.JSONMode
		wantFormat bool
	}{
		{"always asks for format=json", vlm.JSONModeAlways, true},
		{"text-only omits format with images", vlm.JSONModeTextOnly, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var gotBody []byte
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				gotBody, _ = io.ReadAll(r.Body)
				fmt.Fprint(w, `{"message":{"content":"{}"}}`)
			}))
			defer srv.Close()

			client := buildClient(EndpointConfig{Provider: ProviderOllama, URL: srv.URL, Model: "m"}, c.mode)
			if _, err := client.Recognize(context.Background(), "p", [][]byte{{1}}); err != nil {
				t.Fatalf("Recognize: %v", err)
			}
			var req struct {
				Format string `json:"format"`
			}
			if err := json.Unmarshal(gotBody, &req); err != nil {
				t.Fatalf("decode request body %s: %v", gotBody, err)
			}
			if hasFormat := req.Format == "json"; hasFormat != c.wantFormat {
				t.Errorf("body %s carries format=json %v, want %v", gotBody, hasFormat, c.wantFormat)
			}
		})
	}
}
