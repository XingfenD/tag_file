package vlm_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/XingfenD/tag_file/pkg/vlm"
)

// chatRequest is the test side mirror of what the client posts. It lives here
// because ollama.go keeps its own request structs unexported, and decoding into
// a *bool for stream is what lets the test tell "stream": false apart from a
// missing stream key.
type chatRequest struct {
	Model    string `json:"model"`
	Stream   *bool  `json:"stream"`
	Format   string `json:"format"`
	Messages []struct {
		Role    string   `json:"role"`
		Content string   `json:"content"`
		Images  []string `json:"images"`
	} `json:"messages"`
}

// TestOllamaClient_SendsPromptAndBase64Images checks the whole outbound contract
// of one chat call through a real HTTP round trip: the path, the JSON body
// fields, the plain base64 images and the answer handed back untouched.
func TestOllamaClient_SendsPromptAndBase64Images(t *testing.T) {
	var gotMethod, gotPath, gotContentType string
	var gotReq chatRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotContentType = r.Header.Get("Content-Type")
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if err := json.Unmarshal(body, &gotReq); err != nil {
			t.Errorf("request body is not valid JSON (%s): %v", body, err)
		}
		// A real Ollama answers with more fields than this; the client must read
		// message.content out of them and keep the text byte for byte.
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"model":"llava:13b","message":{"role":"assistant","content":"{\"tags\":[]}"}}`)
	}))
	defer srv.Close()

	// The trailing slash is part of the input: the URL is user configured, so it
	// arrives both ways and must still land on /api/chat.
	client := vlm.NewOllama(srv.URL+"/", "llava:13b")
	prompt := `请为这张图挑标签,分类名固定为 "动物"`
	content, err := client.Complete(context.Background(), prompt, [][]byte{{1, 2, 3}, {4, 5, 6}})
	if err != nil {
		t.Fatalf("Complete(%q, 2 images): %v", prompt, err)
	}
	if content != `{"tags":[]}` {
		t.Errorf("Complete returned %q, want the model text verbatim %q", content, `{"tags":[]}`)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("request method %q, want %s", gotMethod, http.MethodPost)
	}
	if gotPath != "/api/chat" {
		t.Errorf("request path %q, want %q", gotPath, "/api/chat")
	}
	if gotContentType != "application/json" {
		t.Errorf("Content-Type %q, want application/json", gotContentType)
	}
	if gotReq.Model != "llava:13b" {
		t.Errorf("body model %q, want llava:13b", gotReq.Model)
	}
	if gotReq.Stream == nil {
		t.Error(`body has no "stream" key, want "stream": false`)
	} else if *gotReq.Stream {
		t.Error("body stream is true, want false: a streamed answer cannot be read as one JSON document")
	}
	if gotReq.Format != "json" {
		t.Errorf(`body format %q, want "json"`, gotReq.Format)
	}
	if len(gotReq.Messages) != 1 {
		t.Fatalf("body has %d messages, want exactly 1: %s", len(gotReq.Messages), prompt)
	}
	msg := gotReq.Messages[0]
	if msg.Role != "user" {
		t.Errorf("messages[0].role %q, want user", msg.Role)
	}
	if msg.Content != prompt {
		t.Errorf("messages[0].content %q, want the prompt %q", msg.Content, prompt)
	}

	// Ollama wants bare base64 with no "data:image/jpeg;base64," prefix, in the
	// order the frames came in.
	wantImages := []string{
		base64.StdEncoding.EncodeToString([]byte{1, 2, 3}),
		base64.StdEncoding.EncodeToString([]byte{4, 5, 6}),
	}
	if len(msg.Images) != len(wantImages) {
		t.Fatalf("messages[0].images is %v, want %v", msg.Images, wantImages)
	}
	for i, want := range wantImages {
		if msg.Images[i] != want {
			t.Errorf("images[%d] = %q, want %q", i, msg.Images[i], want)
		}
	}
}

// TestOllamaClient_HTTPErrorAndEmptyContent covers the two failure shapes of an
// answered request: a non-2xx status, whose body has to survive into the error
// text for diagnosis, and a 200 whose content is empty, which must not look like
// a successful run that proposed nothing.
func TestOllamaClient_HTTPErrorAndEmptyContent(t *testing.T) {
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "boom")
	}))
	defer failSrv.Close()

	content, err := vlm.NewOllama(failSrv.URL, "llava:13b").Complete(context.Background(), "p", [][]byte{{1}})
	if err == nil {
		t.Fatalf("Complete on a 500 answered %q, want an error", content)
	}
	var statusErr *vlm.HTTPStatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("error %v (%T), want *vlm.HTTPStatusError", err, err)
	}
	if statusErr.StatusCode != http.StatusInternalServerError || !strings.Contains(string(statusErr.Body), "boom") {
		t.Errorf("HTTPStatusError = {Status:%d Body:%q}, want 500 and boom", statusErr.StatusCode, statusErr.Body)
	}
	if content != "" {
		t.Errorf("Complete returned %q next to an error, want the empty string", content)
	}

	// Diagnosis needs the beginning of the body, not all of it: an error page can
	// be many kilobytes and would otherwise be pasted into the task log.
	longSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprint(w, strings.Repeat("x", 250)+"TAIL")
	}))
	defer longSrv.Close()

	if _, err := vlm.NewOllama(longSrv.URL, "llava:13b").Complete(context.Background(), "p", nil); err == nil {
		t.Fatal("Complete on a 502 answered without an error")
	} else {
		if !strings.Contains(err.Error(), strings.Repeat("x", 200)) {
			t.Errorf("error %q, want the first 200 characters of the body", err)
		}
		if strings.Contains(err.Error(), "TAIL") {
			t.Errorf("error %q carries the tail of a long body, want it truncated at 200 characters", err)
		}
	}

	emptySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"message":{"role":"assistant","content":""}}`)
	}))
	defer emptySrv.Close()

	content, err = vlm.NewOllama(emptySrv.URL, "llava:13b").Complete(context.Background(), "p", [][]byte{{1}})
	if err == nil {
		t.Fatalf("Complete on empty content answered %q, want an error", content)
	}
	if !errors.Is(err, vlm.ErrEmptyResponse) {
		t.Errorf("error %q, want ErrEmptyResponse", err)
	}
}

// TestOllamaClient_MissingModelAndTimeout covers the two ways a call must end
// without ever reaching a model: an unconfigured client fails fast, and a server
// that never answers is cut off by the caller's deadline instead of hanging the
// caller forever.
func TestOllamaClient_MissingModelAndTimeout(t *testing.T) {
	var hits atomic.Int32
	// release stands in for a model that never answers: the handler blocks until
	// the test lets it go, so srv.Close() cannot hang on an outstanding request.
	// The time.After branch is only insurance for the case where an assertion
	// below fails and the test returns without releasing it.
	var releaseOnce sync.Once
	release := make(chan struct{})
	releaseHandler := func() { releaseOnce.Do(func() { close(release) }) }

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		select {
		case <-release:
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()
	// Registered after srv.Close so it runs first: the handler has to be let go
	// before Close waits for the outstanding request.
	defer releaseHandler()

	// The model name is what a request cannot be built without, so the check
	// comes before any byte is sent.
	if _, err := vlm.NewOllama(srv.URL, "").Complete(context.Background(), "p", [][]byte{{1}}); !errors.Is(err, vlm.ErrMissingModel) {
		t.Errorf("empty model error = %v, want ErrMissingModel", err)
	}
	// An empty URL is what the user clearing the config entry leaves behind,
	// which must not turn into a dial against a relative address.
	if _, err := vlm.NewOllama("", "llava:13b").Complete(context.Background(), "p", [][]byte{{1}}); !errors.Is(err, vlm.ErrMissingBaseURL) {
		t.Errorf("empty base URL error = %v, want ErrMissingBaseURL", err)
	}
	if got := hits.Load(); got != 0 {
		t.Errorf("the server was contacted %d times by an unconfigured client, want 0", got)
	}

	client := vlm.NewOllama(srv.URL, "llava:13b")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	started := time.Now()
	_, err := client.Complete(ctx, "p", [][]byte{{1}})
	elapsed := time.Since(started)
	// The call is over, so the blocked handler can go now instead of waiting for
	// the deferred release.
	releaseHandler()
	if err == nil {
		t.Fatal("Complete against a silent server answered without an error")
	}
	if elapsed > 5*time.Second {
		t.Errorf("Complete took %s against a silent server, want the deadline to end it", elapsed)
	}
	// The caller's own deadline is what fired here, so the error has to stay
	// attributable to it (errors.Is on the deadline).
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("error %v does not report the deadline that was exceeded", err)
	}
}

// TestOllamaClient_UndecodableSuccessBody pins the third shape of an answered
// request: a 200 whose body is not JSON at all (an HTML error page behind a proxy,
// a plain-text gateway). The error has to name the parse failure, not an empty
// answer.
func TestOllamaClient_UndecodableSuccessBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "not json at all")
	}))
	defer srv.Close()

	content, err := vlm.NewOllama(srv.URL, "llava:13b").Complete(context.Background(), "p", [][]byte{{1}})
	if err == nil {
		t.Fatalf("Complete on a non-JSON 200 answered %q, want an error", content)
	}
	var decodeErr *vlm.DecodeError
	if !errors.As(err, &decodeErr) {
		t.Fatalf("error %v (%T), want *vlm.DecodeError", err, err)
	}
	if errors.Is(err, vlm.ErrEmptyResponse) {
		t.Errorf("error %q blames an empty answer, want the parse failure named instead", err)
	}
	if content != "" {
		t.Errorf("Complete returned %q next to an error, want the empty string", content)
	}
	// The body goes into the error for diagnosis, so it has to survive here too.
	if !strings.Contains(err.Error(), "not json at all") {
		t.Errorf("error %q, want the offending response body quoted in it", err)
	}
}

// TestOllamaClient_EmptyImageListSendsAnArray pins the other half of the happy
// path: a request with no frames at all. The client pre-allocates its encoded image
// slice, so images marshals as [] rather than null, and Ollama always sees the key
// it expects. A nil slice would send "images": null.
func TestOllamaClient_EmptyImageListSendsAnArray(t *testing.T) {
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotBody, _ = io.ReadAll(r.Body)
		fmt.Fprint(w, `{"message":{"role":"assistant","content":"{\"tags\":[]}"}}`)
	}))
	defer srv.Close()

	content, err := vlm.NewOllama(srv.URL, "llava:13b").Complete(context.Background(), "p", nil)
	if err != nil {
		t.Fatalf("Complete with no images: %v", err)
	}
	if content != `{"tags":[]}` {
		t.Errorf("Complete returned %q, want the model text verbatim %q", content, `{"tags":[]}`)
	}

	var got chatRequest
	if err := json.Unmarshal(gotBody, &got); err != nil {
		t.Fatalf("request body is not valid JSON (%s): %v", gotBody, err)
	}
	if len(got.Messages) != 1 {
		t.Fatalf("body has %d messages, want exactly 1: %s", len(got.Messages), gotBody)
	}
	// encoding/json decodes "images": null into a nil slice and [] into a non-nil
	// empty one, which is what tells the two shapes apart here.
	if got.Messages[0].Images == nil {
		t.Errorf(`messages[0].images is null or absent, want the empty array []: %s`, gotBody)
	}
	if len(got.Messages[0].Images) != 0 {
		t.Errorf("messages[0].images has %d entries for a call with no frames, want 0", len(got.Messages[0].Images))
	}
}

// TestOllamaClient_JSONMode covers the transport's JSON switch: off sends no
// format key, always sends it, and text-only sends it only without frames.
func TestOllamaClient_JSONMode(t *testing.T) {
	cases := []struct {
		name   string
		mode   vlm.JSONMode
		images [][]byte
		want   string
	}{
		{"off", vlm.JSONModeOff, [][]byte{{1}}, ""},
		{"always with image", vlm.JSONModeAlways, [][]byte{{1}}, "json"},
		{"text-only with image", vlm.JSONModeTextOnly, [][]byte{{1}}, ""},
		{"text-only without image", vlm.JSONModeTextOnly, nil, "json"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got chatRequest
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if err := json.Unmarshal(body, &got); err != nil {
					t.Errorf("request body is not valid JSON (%s): %v", body, err)
				}
				fmt.Fprint(w, `{"message":{"content":"{}"}}`)
			}))
			defer srv.Close()

			client := vlm.NewOllama(srv.URL, "m", vlm.WithJSONMode(c.mode))
			if _, err := client.Complete(context.Background(), "p", c.images); err != nil {
				t.Fatalf("Complete: %v", err)
			}
			if got.Format != c.want {
				t.Errorf("format = %q, want %q", got.Format, c.want)
			}
		})
	}
}
