package llm

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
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
	Window      int                            // the context size, once known
	Rows        int                            // so many copies of the same whole lines are a loop; at least 5
	Silent      func(seconds float64)          // called every few seconds while no word of a reply has come; may be nil
	Left        func() float64                 // seconds until everything has to end; a reply is then cut with "over"

	url        *url.URL
	apiKey     string
	Quiet      bool            // the next requests ask for no thinking, whatever thinkChars says
	Brief      bool            // the next requests ask for a thought of at most briefThought
	Pull       float64         // added to the score of the token that ends a thought, while the model thinks; 0: nothing
	endThought int             // the number of that token at this server; 0: not asked yet, -1: it has none
	tokenAsked int             // how often it was asked for
	AsShown    bool            // a reply keeps the space in a mark that was shown with one (the rule marks-back, off)
	deaf       bool            // it thought although it was asked not to: its answers need the room for a thought
	thinkChars int             // below 0: as the model and its server do it
	patience   int             // characters of thinking; grows for a model that thinks although it was told not to
	without    map[string]bool // what this server does not take in a request
	http       *http.Client
}

// ThinkOn lets the model think, up to fullThought where its server can end a thought. An endless thought is still cut.
const ThinkOn = -1

const briefThought = 1280 // characters, 256 tokens

// fullThought is how long a model may think with ThinkOn, in characters: 1,000 tokens. At 2,000 a 40B model wrote programs in its head and was cut off
// in the middle of them. With half of it a useful action cost 21 seconds and not 48, and a project of four steps was right three times of three.
const fullThought = 5000

// enough ends a thought that came to its limit. Without a sentence the model goes on in its answer as if it still thought.
const enough = "\n\nI have thought enough; time to act.\n"

// Characters. With ThinkOn the model's server may end the thought itself, often at 4,000 tokens, which is about 16,000 characters. The
// cut must come well after that, or it throws away replies that are whole.
const mostThought, mostWithOn = 16000, 24000

// New makes a client with the usual limits (180, 45 and 300 seconds); change the fields for others. thinkChars is how long
// the model may think in a turn, 0 for not at all, ThinkOn for as the model and its server do it.
func New(address, model, apiKey string, thinkChars int) *Client {
	patience := max(thinkChars, 400)
	if thinkChars < 0 {
		patience = mostWithOn
	}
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
		Model: model, FirstTokenS: 180, IdleS: 45, TurnS: 300, Beat: func(float64, string) {}, Left: func() float64 { return 1e9 },
		url: parsed, apiKey: apiKey, thinkChars: thinkChars, patience: patience, without: map[string]bool{},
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

// ask is a small question: status and body within the time limit, or an error. Status 0 without an error: the server took the call
// and said nothing.
func (c *Client) ask(method, path, body string, limit time.Duration) (int, string, error) {
	// Not longer than the run has left: with a server that takes every call and says nothing, one of 18 seconds ended after 40.
	ctx, cancel := context.WithTimeout(context.Background(), min(limit, max(time.Second, seconds(c.Left()))))
	defer cancel()
	var connected atomic.Bool
	traced := httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected.Store(true) }})
	res, err := c.request(traced, method, path, body)
	if err != nil {
		if connected.Load() && ctx.Err() != nil {
			err = nil
		}
		return 0, "", err
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, largest))
	if ctx.Err() != nil {
		return res.StatusCode, "", nil
	}
	return res.StatusCode, c.hide(string(answer)), err
}

// hide takes the key out of what a server says: some repeat it in their errors, which end up in logs and on terminals.
func (c *Client) hide(text string) string {
	if len(c.apiKey) < 12 {
		return text
	}
	return strings.ReplaceAll(text, c.apiKey, "***")
}

// patient is how long a small question may take when the server has to load the model for it: as the first word of a reply, and never
// longer than the run.
func (c *Client) patient() time.Duration { return seconds(max(0, min(c.FirstTokenS, c.Left()))) }

// Healthy: is something there to ask? Not every server has a list of models; one that is still loading says 503.
func (c *Client) Healthy() bool {
	status, _, err := c.ask("GET", c.api("/models"), "", quick)
	return err == nil && (status < 502 || status > 504)
}

// ContextSize is the window the server really gives the model: llama-server /props, LM Studio /api/v0/models, Ollama /api/ps. 0 if
// unknown.
//
// Ollama silently drops the start of a prompt that is too long, so guessing high would lose the task itself: 4096, its default, if it
// does not say.
func (c *Client) ContextSize() int { return c.contextSize(true) }

// SizeNow is the same for a model that has just answered: it is loaded, and no request is made that would load it.
func (c *Client) SizeNow() int { return c.contextSize(false) }

func (c *Client) contextSize(load bool) int {
	if status, body, err := c.ask("GET", "/props", "", quick); err == nil && status == http.StatusOK {
		settings, _ := object(body).Get("default_generation_settings").(*py.Object)
		if n := whole(settings.Get("n_ctx")); n > 0 {
			return n
		}
	}
	if n := c.studioSize(); n > 0 {
		return n
	}
	if load { // an empty request loads the model without generating; one that has just answered is loaded
		if _, _, err := c.ask("POST", "/api/generate", py.Dumps(py.NewObject("model", c.Model), true), c.patient()); err != nil {
			return 0
		}
	}
	status, body, err := c.ask("GET", "/api/ps", "", quick)
	loaded, isList := object(body).Get("models").([]any)
	if err != nil || status != http.StatusOK || !isList {
		return 0
	}
	for _, row := range rows(loaded) {
		for _, name := range []string{row.String("name"), row.String("model")} {
			// Ollama calls "qwen3" "qwen3:latest"
			if name != "" && (name == c.Model || name == c.Model+":latest") {
				if n := whole(row.Get("context_length")); n > 0 {
					return n
				}
			}
		}
	}
	return 4096
}

func (c *Client) studioSize() int {
	_, body, _ := c.ask("GET", "/api/v0/models", "", quick)
	for _, row := range rows(object(body).Get("data")) {
		if row.String("id") != c.Model {
			continue
		}
		if row.String("state") == "loaded" {
			return whole(row.Get("loaded_context_length"))
		}
		return min(8192, whole(row.Get("max_context_length")))
	}
	return 0
}

// Models are the names the server lists.
func (c *Client) Models() []string {
	_, body, _ := c.ask("GET", c.api("/models"), "", quick)
	var out []string
	for _, row := range rows(object(body).Get("data")) {
		if id := row.String("id"); id != "" {
			out = append(out, id)
		}
	}
	return out
}

// Lists: does it answer with a list of models, even an empty one? A new Ollama has none yet.
func (c *Client) Lists() bool {
	status, body, _ := c.ask("GET", c.api("/models"), "", quick)
	return status == http.StatusOK && slices.Contains(object(body).Keys(), "data")
}

// Meant is the address with /v1, when that one lists models: people forget the end of it.
func (c *Client) Meant() string {
	near := *c.url
	near.Path, near.RawPath = "/v1", ""
	if near == *c.url {
		return ""
	}
	other := *c
	other.url = &near
	if !other.Lists() {
		return ""
	}
	return near.String()
}

// BadAddress says what is wrong with an address that no request can go to. "" is fine.
func BadAddress(address string) string {
	const like = "The one of Ollama is http://127.0.0.1:11434/v1"
	if strings.TrimSpace(address) == "" {
		return "the address of the model server is empty. " + like
	}
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	if parsed, err := url.Parse(address); err != nil || parsed.Hostname() == "" || parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Sprintf("%s is no address of a model server. %s", py.Repr(address), like)
	}
	return ""
}

var cannotChat = regexp.MustCompile(`(?i)embed|rerank`)

// FirstModel is "" when there is none. LM Studio lists its embedding model too.
func (c *Client) FirstModel() string { return FirstOf(c.Models()) }

func FirstOf(names []string) string {
	for _, name := range names {
		if !cannotChat.MatchString(name) {
			return name
		}
	}
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// WantsKey: llama-server gives the list to anyone, and nothing else.
func (c *Client) WantsKey() bool {
	for _, path := range []string{c.api("/models"), "/props"} {
		if status, _, _ := c.ask("GET", path, "", quick); status == http.StatusUnauthorized || status == http.StatusForbidden {
			return true
		}
	}
	return false
}

// Trial is what the server says to the smallest request there is, status 0 if nothing. A name that is not in the list can still work:
// llama-server takes any.
func (c *Client) Trial(model string) (int, string) {
	var name any
	if model != "" {
		name = model
	}
	body := py.NewObject("model", name, "max_tokens", 1, "messages", []Message{{Role: "user", Content: "hi"}})
	status, answer, _ := c.ask("POST", c.api("/chat/completions"), py.Dumps(body, true), c.patient())
	return status, answer
}

// Works: does the server do the smallest request there is?
func (c *Client) Works() bool {
	status, said := c.Trial(c.Model)
	return status == http.StatusOK && said != "" && !py.Truthy(object(said).Get("error"))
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
