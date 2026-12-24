// Package ai asks a model for text, of whoever the user chose: any that
// speaks as OpenAI's API does, which those the app names all do, and
// the programs that run a model on the computer.
package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
)

// A Vendor is somebody to ask, as the user knows them: by the name of
// what they use, not of who makes it.
type Vendor struct {
	ID   string // what the settings keep
	Name string // as people call it; "" for those the app names itself
	// Base is where it answers, to which /models and /chat/completions
	// are added; "" for one whose address the user gives.
	Base string
	// Keys is the page where one gets a key, "" for none.
	Keys string
	// Local: it runs on the computer, and nothing leaves it. It needs no
	// key, and its address can be changed.
	Local bool
}

// The vendors whose addresses the user gives.
const (
	Local = "local"
	Other = "other"
)

// Vendors are those the app offers, in the order it lists them.
var Vendors = []Vendor{
	{ID: "gemini", Name: "Gemini", Base: "https://generativelanguage.googleapis.com/v1beta/openai", Keys: "https://aistudio.google.com/apikey"},
	{ID: "claude", Name: "Claude", Base: "https://api.anthropic.com/v1", Keys: "https://platform.claude.com/settings/keys"},
	{ID: "chatgpt", Name: "ChatGPT", Base: "https://api.openai.com/v1", Keys: "https://platform.openai.com/api-keys"},
	{ID: "grok", Name: "Grok", Base: "https://api.x.ai/v1", Keys: "https://console.x.ai"},
	{ID: Local, Base: "http://localhost:11434/v1", Local: true},
	{ID: Other},
}

// VendorOf returns the vendor of an ID, and whether there is one.
func VendorOf(id string) (Vendor, bool) {
	i := slices.IndexFunc(Vendors, func(v Vendor) bool { return v.ID == id })
	if i < 0 {
		return Vendor{}, false
	}
	return Vendors[i], true
}

// Why a vendor did not answer, where the app can tell.
var (
	ErrKey   = errors.New("the key was refused")       // wrong, or taken back
	ErrQuota = errors.New("nothing left to spend")     // or asked too often
	ErrLarge = errors.New("too much was sent at once") // more than the model reads
	ErrModel = errors.New("there is no such model")
	ErrBusy  = errors.New("too many are asking") // for now: it may answer later
)

// An Error is what a vendor said when it refused, with which of the
// above it is when the app can tell.
type Error struct {
	Kind error // nil when it is none of them
	Said string
	// Status is what the vendor answered with.
	Status int
}

func (e *Error) Error() string { return e.Said }
func (e *Error) Unwrap() error { return e.Kind }

// refused reads why a vendor refused. They say it each in its own way:
// in an object, in a list of one, or in plain words.
func refused(status int, data []byte) error {
	type said struct {
		Error struct {
			Message string `json:"message"`
			Code    any    `json:"code"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	var one said
	var several []said
	if json.Unmarshal(data, &several) == nil && len(several) > 0 {
		one = several[0]
	} else {
		json.Unmarshal(data, &one)
	}
	e := &Error{Said: one.Error.Message, Status: status}
	if e.Said == "" {
		// The words themselves where the object would be.
		var plain struct {
			Error string `json:"error"`
		}
		json.Unmarshal(data, &plain)
		e.Said = plain.Error
	}
	if e.Said == "" {
		e.Said = strings.TrimSpace(string(data))
		if len(e.Said) > 200 || e.Said == "" {
			e.Said = http.StatusText(status)
		}
	}
	what := strings.ToLower(fmt.Sprint(one.Error.Code) + " " + one.Error.Type + " " + e.Said)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden || strings.Contains(what, "api key") || strings.Contains(what, "api_key"):
		e.Kind = ErrKey
	case status == http.StatusRequestEntityTooLarge || strings.Contains(what, "context_length") || strings.Contains(what, "context length") || strings.Contains(what, "too long") || strings.Contains(what, "too large"):
		e.Kind = ErrLarge
	case status == http.StatusTooManyRequests || status == http.StatusPaymentRequired || strings.Contains(what, "quota") || strings.Contains(what, "billing"):
		e.Kind = ErrQuota
	case status == http.StatusNotFound || strings.Contains(what, "model_not_found"):
		e.Kind = ErrModel
	case status == http.StatusServiceUnavailable || status == 529 || strings.Contains(what, "overloaded") || strings.Contains(what, "high demand") || strings.Contains(what, "unavailable"):
		e.Kind = ErrBusy
	}
	return e
}

// ask sends a request to a vendor, with the key when there is one.
func ask(ctx context.Context, client *http.Client, method, address, key string, body any) (*http.Response, error) {
	var send io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		send = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, address, send)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "catree")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	authorize(req, key)
	if client == nil {
		client = http.DefaultClient
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 400 {
		defer res.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		return nil, refused(res.StatusCode, data)
	}
	return res, nil
}

// authorize says who asks, as the one asked wants it said: with the key
// as a bearer, as all do for what they answer in the manner of OpenAI. The
// list of the models of Claude is not of that manner: it is Anthropic's
// own, which takes the key under its own name, and the version of its API.
func authorize(req *http.Request, key string) {
	if req.URL.Host == "api.anthropic.com" && strings.HasSuffix(req.URL.Path, "/models") {
		req.Header.Set("anthropic-version", "2023-06-01")
		if key != "" {
			req.Header.Set("x-api-key", key)
		}
		// All of them at once: it lists twenty when it is not told.
		query := req.URL.Query()
		query.Set("limit", "1000")
		req.URL.RawQuery = query.Encode()
		return
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}

// Models returns the models a vendor has for the key, as it names them:
// those it has settled first, in the order it lists them, then those it
// is still trying or has dated, in theirs.
func Models(ctx context.Context, client *http.Client, base, key string) ([]string, error) {
	res, err := ask(ctx, client, http.MethodGet, strings.TrimRight(base, "/")+"/models", key, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var got struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&got); err != nil {
		return nil, err
	}
	var models []string
	for _, m := range got.Data {
		if id := Named(m.ID); id != "" && Writes(id) {
			models = append(models, id)
		}
	}
	slices.SortStableFunc(models, func(x, y string) int {
		switch sx, sy := Settled(x), Settled(y); {
		case sx && !sy:
			return -1
		case sy && !sx:
			return 1
		}
		return 0
	})
	return models, nil
}

// What the name of a model that is not the one to choose first has in
// it, or ends with: one being tried, or one kept as it was on a day.
var unsettled = regexp.MustCompile(`(?i)preview|exp(erimental)?\b|beta|alpha|-\d{3,}$|\d{4}-\d{2}-\d{2}$|-\d{2}-\d{2}$|-\d{2}-\d{4}$`)

// Settled tells whether a model is one its vendor has settled, as far as
// its name says: not one being tried, nor one dated.
func Settled(model string) bool { return !unsettled.MatchString(model) }

// What the names of the models that do not write text have in them: the
// vendors list those that draw, speak, listen or compare with the rest,
// and say of none which it is.
var notText = []string{"embed", "tts", "whisper", "audio", "speech", "transcribe", "realtime", "image", "imagen", "dall-e", "veo", "sora", "video", "lyria", "moderation", "rerank", "aqa"}

// Writes tells whether a model writes text, as far as its name says.
func Writes(model string) bool {
	model = strings.ToLower(model)
	return !slices.ContainsFunc(notText, func(part string) bool { return strings.Contains(model, part) })
}

// Named is the name of a model as it is asked for by: Gemini lists its
// own each under "models/", and knows none by that when asked.
func Named(model string) string { return strings.TrimPrefix(model, "models/") }

// A Question is what a model is asked: how it is to answer, and what
// about.
type Question struct {
	Base, Key, Model string
	System, User     string
}

// Ask asks a model and returns what it wrote. It is told to sofar, when
// there is one, as it comes: all of it so far, each time there is more.
func Ask(ctx context.Context, client *http.Client, q Question, sofar func(string)) (string, error) {
	messages := []map[string]string{{"role": "user", "content": q.User}}
	if q.System != "" {
		messages = slices.Insert(messages, 0, map[string]string{"role": "system", "content": q.System})
	}
	res, err := ask(ctx, client, http.MethodPost, strings.TrimRight(q.Base, "/")+"/chat/completions", q.Key,
		map[string]any{"model": Named(q.Model), "messages": messages, "stream": true})
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var text strings.Builder
	lines := bufio.NewScanner(res.Body)
	lines.Buffer(make([]byte, 0, 64<<10), 4<<20)
	for lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data:")
		if !ok {
			continue // a line between two, or one that says something else
		}
		data = strings.TrimSpace(data)
		if data == "[DONE]" {
			break
		}
		var part struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			// An object or plain words, as the one who answers has it:
			// read as either, it is not taken for a line that says nothing.
			Error json.RawMessage `json:"error"`
		}
		if json.Unmarshal([]byte(data), &part) != nil {
			continue
		}
		if saysError(part.Error) {
			return text.String(), refused(0, []byte(data))
		}
		for _, c := range part.Choices {
			text.WriteString(c.Delta.Content)
		}
		if sofar != nil && len(part.Choices) > 0 {
			sofar(text.String())
		}
	}
	if err := lines.Err(); err != nil {
		return text.String(), err
	}
	// Nothing at all is no answer: what answered is something else than
	// a model, as at an address that is not the service's, or one that
	// had nothing to say.
	if strings.TrimSpace(text.String()) == "" {
		return "", ErrSilent
	}
	return text.String(), nil
}

// saysError reports whether what a line of an answer has for an error
// says one: not when it is nothing, as some have it with every line.
func saysError(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "", "null", `""`, "{}", "false":
		return false
	}
	return true
}
