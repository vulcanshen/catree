package ai

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// A vendor is asked which models it has, and for text, which comes a
// little at a time; what it refuses is told as what it is.
func TestAskAVendor(t *testing.T) {
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		asked = append(asked, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		switch {
		case r.Header.Get("Authorization") == "Bearer wrong":
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": {"message": "Incorrect API key provided", "code": "invalid_api_key"}}`))
		case r.Header.Get("Authorization") == "Bearer spent":
			// As Gemini says it: in a list.
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`[{"error": {"code": 429, "message": "You exceeded your current quota", "status": "RESOURCE_EXHAUSTED"}}]`))
		case r.Header.Get("Authorization") == "Bearer long":
			w.WriteHeader(http.StatusBadRequest)
			w.Write([]byte(`{"error": {"message": "This model's maximum context length is 8 tokens", "code": "context_length_exceeded"}}`))
		case r.Header.Get("Authorization") == "Bearer busy":
			w.WriteHeader(http.StatusServiceUnavailable)
			w.Write([]byte(`[{"error": {"code": 503, "message": "This model is currently experiencing high demand.", "status": "UNAVAILABLE"}}]`))
		case r.Header.Get("Authorization") == "Bearer plain":
			w.WriteHeader(http.StatusBadGateway)
			w.Write([]byte("upstream is down"))
		case r.URL.Path == "/v1/models":
			w.Write([]byte(`{"object": "list", "data": [{"id": "small"}, {"id": "models/large"}, {"id": ""}, {"id": "models/text-embedding-4"}, {"id": "large-TTS"}]}`))
		case r.URL.Path == "/v1/chat/completions" && strings.Contains(string(body), `"model":"gone"`):
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"error": {"message": "The model gone does not exist"}}`))
		case r.URL.Path == "/v1/chat/completions" && strings.Contains(string(body), `"model":"breaks"`):
			w.Write([]byte("data: {\"choices\": [{\"delta\": {\"content\": \"Half\"}}]}\n\ndata: {\"error\": {\"message\": \"overloaded\"}}\n\n"))
		case r.URL.Path == "/v1/chat/completions" && strings.Contains(string(body), `"model":"local"`):
			// As a model on the computer says it: in plain words, not in an object.
			w.Write([]byte("data: {\"error\": \"model requires more system memory\"}\n\n"))
		case r.URL.Path == "/v1/chat/completions":
			w.Header().Set("Content-Type", "text/event-stream")
			w.Write([]byte(": a note\n\ndata: {\"choices\": [{\"delta\": {\"role\": \"assistant\"}}]}\n\n" +
				"data: {\"choices\": [{\"delta\": {\"content\": \"Fix the \"}}]}\n\n" +
				"data:{\"choices\": [{\"delta\": {\"content\": \"parser\"}}]}\n\n" +
				"data: {\"choices\": [], \"usage\": {}}\n\ndata: [DONE]\n\ndata: {\"choices\": [{\"delta\": {\"content\": \"after\"}}]}\n\n"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ctx := context.Background()
	base := srv.URL + "/v1/" // with or without the stroke at its end

	models, err := Models(ctx, nil, base, "k")
	if err != nil || !slices.Equal(models, []string{"small", "large"}) {
		t.Fatalf("models: %q, %v", models, err)
	}
	// A model on the computer is asked without a key.
	if _, err := Models(ctx, nil, srv.URL+"/v1", ""); err != nil {
		t.Fatal(err)
	}
	var came []string
	got, err := Ask(ctx, nil, Question{Base: base, Key: "k", Model: "small", System: "Be brief.", User: "What changed?"}, func(s string) { came = append(came, s) })
	if err != nil || got != "Fix the parser" {
		t.Fatalf("asked: %q, %v", got, err)
	}
	if want := []string{"", "Fix the ", "Fix the parser"}; !slices.Equal(came, want) {
		t.Errorf("as it came: %q", came)
	}
	if got, err := Ask(ctx, nil, Question{Base: base, Model: "models/small", User: "Hi"}, nil); err != nil || got != "Fix the parser" {
		t.Errorf("with nothing told as it comes: %q, %v", got, err)
	}
	want := []string{
		"GET /v1/models Bearer k ",
		"GET /v1/models  ",
		`POST /v1/chat/completions Bearer k {"messages":[{"content":"Be brief.","role":"system"},{"content":"What changed?","role":"user"}],"model":"small","stream":true}`,
		`POST /v1/chat/completions  {"messages":[{"content":"Hi","role":"user"}],"model":"small","stream":true}`,
	}
	if !slices.Equal(asked, want) {
		t.Errorf("asked:\n%s", strings.Join(asked, "\n"))
	}

	for _, no := range []struct {
		key, model string
		kind       error
		said       string
	}{
		{"wrong", "small", ErrKey, "Incorrect API key provided"},
		{"spent", "small", ErrQuota, "You exceeded your current quota"},
		{"long", "small", ErrLarge, "This model's maximum context length is 8 tokens"},
		{"k", "gone", ErrModel, "The model gone does not exist"},
		{"plain", "small", nil, "upstream is down"},
		{"busy", "small", ErrBusy, "This model is currently experiencing high demand."},
		{"k", "breaks", ErrBusy, "overloaded"},
		{"k", "local", nil, "model requires more system memory"},
	} {
		_, err := Ask(ctx, nil, Question{Base: base, Key: no.key, Model: no.model, User: "Hi"}, nil)
		var e *Error
		if !errors.As(err, &e) || e.Said != no.said || e.Kind != no.kind {
			t.Errorf("with %s and %s: %v (%+v)", no.key, no.model, err, e)
		}
	}
	if _, err := Models(ctx, nil, base, "wrong"); !errors.Is(err, ErrKey) {
		t.Errorf("the models, with a key that is wrong: %v", err)
	}
	if v, ok := VendorOf("gemini"); !ok || v.Name != "Gemini" {
		t.Errorf("Gemini: %+v", v)
	}
	if _, ok := VendorOf("nobody"); ok {
		t.Error("there is a vendor nobody named")
	}
}

// The models of Claude are asked for as Anthropic wants: the key under its
// own name, with the version of the API, and all of them at once. All else
// is asked for with the key as a bearer.
func TestTheModelsOfClaudeAreAskedForAsAnthropicWants(t *testing.T) {
	req, _ := http.NewRequest(http.MethodGet, "https://api.anthropic.com/v1/models", nil)
	authorize(req, "k")
	if req.Header.Get("x-api-key") != "k" || req.Header.Get("anthropic-version") == "" || req.Header.Get("Authorization") != "" {
		t.Errorf("the models of Claude are asked for with %v", req.Header)
	}
	if req.URL.Query().Get("limit") != "1000" {
		t.Errorf("asked for %s", req.URL)
	}
	for _, address := range []string{"https://api.anthropic.com/v1/chat/completions", "https://api.openai.com/v1/models"} {
		req, _ := http.NewRequest(http.MethodPost, address, nil)
		authorize(req, "k")
		if req.Header.Get("Authorization") != "Bearer k" || req.Header.Get("x-api-key") != "" || req.URL.RawQuery != "" {
			t.Errorf("%s is asked with %v", address, req.Header)
		}
	}
}

// A line of an answer says what failed only where it says something: an
// error that is nothing, as some have with every line, is none.
func TestAnErrorThatSaysNothingIsNone(t *testing.T) {
	for raw, want := range map[string]bool{
		``: false, `null`: false, `""`: false, `{}`: false, `false`: false, ` null `: false,
		`"out of memory"`: true, `{"message": "no"}`: true,
	} {
		if got := saysError([]byte(raw)); got != want {
			t.Errorf("%q: %v", raw, got)
		}
	}
}
