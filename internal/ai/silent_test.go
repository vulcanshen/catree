package ai_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/vulcanshen/catree/internal/ai"
)

// An answer with nothing in it is no answer: a page of some other
// server at a wrong address, or a stream with no words, is said so, for
// the next service to be asked and the address not to be taken as good.
func TestAnAnswerWithNothingInItIsNone(t *testing.T) {
	for name, body := range map[string]string{
		"a page":          "<html>Welcome</html>",
		"not a stream":    `{"choices": [{"message": {"content": "all at once"}}]}`,
		"an empty stream": "data: {\"choices\": [{\"delta\": {\"content\": \"\"}}]}\n\ndata: [DONE]\n\n",
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(body)) }))
		text, err := ai.Ask(context.Background(), srv.Client(), ai.Question{Base: srv.URL, Model: "m", User: "hello"}, nil)
		srv.Close()
		if !errors.Is(err, ai.ErrSilent) {
			t.Errorf("%s: %q, %v", name, text, err)
		}
	}
}
