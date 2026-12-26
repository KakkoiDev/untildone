package llm

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/KakkoiDev/untildone/internal/py"
)

const (
	quick   = 5 * time.Second // for the small questions about the server
	largest = 16 << 20        // bytes of one answer or one line that are read
)

// Client talks to one model on one server. All times are seconds and hard limits: whatever the server does, Chat returns
// after FirstTokenS without a word, after IdleS of silence, and TurnS after the first word.
type Client struct {
	Model       string
	FirstTokenS float64
	IdleS       float64
	TurnS       float64
	Beat        func(due float64, note string) // called often: alive now, and again within due seconds
	Extra       *py.Object                     // added to every request

	url        *url.URL
	apiKey     string
	thinkChars int
	patience   int // characters of thinking; grows for a model that thinks although it was told not to
	http       *http.Client
}

// New makes a client with the usual limits (180, 45 and 300 seconds); change the fields for others. thinkChars is how long
// the model may think in a turn, 0 for not at all.
func New(address, model, apiKey string, thinkChars int) *Client {
	address = strings.TrimRight(address, "/")
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	parsed, err := url.Parse(address)
	if err != nil {
		parsed = &url.URL{Scheme: "http"} // every request then fails, and says that there is no host
	}
	parsed = &url.URL{Scheme: parsed.Scheme, Host: parsed.Host, Path: parsed.Path, RawPath: parsed.RawPath}
	return &Client{
		Model: model, FirstTokenS: 180, IdleS: 45, TurnS: 300, Beat: func(float64, string) {},
		url: parsed, apiKey: apiKey, thinkChars: thinkChars, patience: max(thinkChars, 400),
		// Nothing between us and the server: no proxy, no redirect, a connection for each request that ends with it.
		http: &http.Client{
			Transport: &http.Transport{DisableKeepAlives: true, DisableCompression: true,
				TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

func (c *Client) request(ctx context.Context, method, path, body string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.url.Scheme+"://"+c.url.Host+path, strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "untildone")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	res, err := c.http.Do(req)
	var outer *url.Error
	if errors.As(err, &outer) {
		err = outer.Err
	}
	return res, err
}

// api is a path below the address the user gave.
func (c *Client) api(path string) string { return c.url.EscapedPath() + path }

// ask is a small question: status and body within the time limit, or an error.
func (c *Client) ask(method, path, body string, limit time.Duration) (int, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	res, err := c.request(ctx, method, path, body)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, largest))
	return res.StatusCode, string(answer), err
}

// Healthy says whether the server answers.
func (c *Client) Healthy() bool {
	status, _, err := c.ask("GET", c.api("/models"), "", quick)
	return err == nil && status == http.StatusOK
}

// ContextSize is the window the server really gives the model: llama-server /props, else Ollama /api/ps. 0 if unknown.
//
// Ollama silently drops the start of a prompt that is too long, so guessing high would lose the task itself.
func (c *Client) ContextSize() int {
	if status, body, err := c.ask("GET", "/props", "", quick); err == nil && status == http.StatusOK {
		settings, _ := object(body).Get("default_generation_settings").(*py.Object)
		if n := whole(settings.Get("n_ctx")); n > 0 {
			return n
		}
	}
	// an empty request loads the model without generating
	if _, _, err := c.ask("POST", "/api/generate", py.Dumps(py.NewObject("model", c.Model), true), seconds(c.FirstTokenS)); err != nil {
		return 0
	}
	status, body, err := c.ask("GET", "/api/ps", "", quick)
	if err != nil || status != http.StatusOK {
		return 0
	}
	for _, row := range rows(object(body).Get("models")) {
		for _, name := range []string{row.String("name"), row.String("model")} {
			// Ollama calls "qwen3" "qwen3:latest"
			if name != "" && (name == c.Model || name == c.Model+":latest") {
				if n := whole(row.Get("context_length")); n > 0 {
					return n
				}
			}
		}
	}
	return 0
}

// Models are the names the server lists.
func (c *Client) Models() []string {
	_, body, err := c.ask("GET", c.api("/models"), "", quick)
	if err != nil {
		return nil
	}
	var out []string
	for _, row := range rows(object(body).Get("data")) {
		if id := row.String("id"); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// FirstModel is "" when there is none.
func (c *Client) FirstModel() string {
	if names := c.Models(); len(names) > 0 {
		return names[0]
	}
	return ""
}

// Refuses: a name that is not in the list can still work (llama-server takes any), so ask.
func (c *Client) Refuses(model string) bool {
	body := py.NewObject("model", model, "max_tokens", 1, "messages", []Message{{"user", "hi"}})
	status, _, err := c.ask("POST", c.api("/chat/completions"), py.Dumps(body, true), seconds(c.FirstTokenS))
	return err == nil && status == http.StatusNotFound
}

func object(text string) *py.Object {
	value, _ := py.Loads(text)
	out, _ := value.(*py.Object)
	return out
}

func rows(value any) []*py.Object {
	list, _ := value.([]any)
	var out []*py.Object
	for _, row := range list {
		if row, good := row.(*py.Object); good {
			out = append(out, row)
		}
	}
	return out
}

func whole(value any) int {
	switch v := value.(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		if math.Abs(v) < 1e15 {
			return int(v)
		}
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(v))
		return n
	}
	return 0
}

func seconds(s float64) time.Duration { return time.Duration(min(s, 1e9) * float64(time.Second)) }
