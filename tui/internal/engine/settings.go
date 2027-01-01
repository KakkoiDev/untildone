package engine

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func (l *Local) settingsPath() string { return filepath.Join(l.folder, "tui.json") }

// Settings are, in the order of the command line: what was chosen on this screen, which counts like an option, the environment, the file of the user.
// The file of a project is read by the command that works there.
func (l *Local) Settings() Settings {
	s, _ := l.chosen()
	return s
}

// chosen also says which of them were chosen on this screen.
func (l *Local) chosen() (Settings, row) {
	s, r := l.given(), l.saved()
	s.URL = cmp.Or(r.str("url"), s.URL)
	if model, ok := r["model"].(string); ok {
		s.Model = model
	}
	if hours := r.num("hours"); hours > 0 {
		s.Hours = hours
	}
	if command, ok := r["server_cmd"].(string); ok {
		s.ServerCmd = command
	}
	if off, ok := r["no_search"].(bool); ok {
		s.NoSearch = off
	}
	return s, r
}

func (l *Local) saved() row {
	r, _ := decodeRow(small(l.settingsPath()))
	return r
}

// given is what counts when nothing was chosen.
func (l *Local) given() Settings {
	return Settings{URL: cmp.Or(os.Getenv("UNTILDONE_URL"), l.fromUser("url"), "http://127.0.0.1:11434/v1"), Model: cmp.Or(os.Getenv("UNTILDONE_MODEL"), l.fromUser("model")),
		Hours: 1, ServerCmd: l.fromUser("server-cmd"), NoSearch: l.searchOff()}
}

// searchOff is what the environment or the file of the user says about the web search of `plan`.
func (l *Local) searchOff() bool {
	if said := os.Getenv("UNTILDONE_SEARCH"); said != "" {
		return said == "none"
	}
	if l.user == nil {
		return false
	}
	options, _ := l.user()
	off := false
	for _, option := range options {
		if option == "--no-search" {
			off = true
		} else if value, ok := strings.CutPrefix(option, "--search="); ok {
			off = value == "none"
		}
	}
	return off
}

func (l *Local) fromUser(name string) (value string) {
	if l.user == nil {
		return ""
	}
	options, _ := l.user() // what is wrong with it is said at the start, and by the runs
	for _, option := range options {
		if found, ok := strings.CutPrefix(option, "--"+name+"="); ok {
			value = found
		}
	}
	return value
}

// options hands the settings to a command. It reads the other places itself, so a model that was not chosen here is left to it: a project may have its own.
func (l *Local) options() []string {
	s, r := l.chosen()
	out := []string{"--url=" + s.URL}
	if _, chosen := r["model"].(string); chosen {
		out = append(out, "--model="+s.Model)
	}
	return out
}

// Save keeps what differs from the environment and the file of the user: the rest goes on following these.
func (l *Local) Save(s Settings) error {
	address, err := address(s.URL)
	if err != nil {
		return err
	}
	if !(s.Hours > 0) || math.IsInf(s.Hours, 0) {
		return errors.New("the hours for one turn must be more than 0, for example 1 or 0.5")
	}
	given, keep := l.given(), row{}
	if address != given.URL {
		keep["url"] = address
	}
	if s.Model = strings.TrimSpace(s.Model); s.Model != given.Model {
		keep["model"] = s.Model
	}
	if s.Hours != given.Hours {
		keep["hours"] = s.Hours
	}
	if s.ServerCmd = strings.TrimSpace(s.ServerCmd); s.ServerCmd != given.ServerCmd {
		keep["server_cmd"] = s.ServerCmd
	}
	if s.NoSearch != given.NoSearch {
		keep["no_search"] = s.NoSearch
	}
	data, err := json.MarshalIndent(keep, "", " ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(l.folder, 0o755); err != nil {
		return problem(l.folder, err)
	}
	return replace(l.settingsPath(), append(data, '\n'))
}

// replace writes the whole file or nothing. CreateTemp makes it readable for its owner only.
func replace(path string, data []byte) error {
	temp, err := os.CreateTemp(filepath.Dir(path), ".tui-*")
	if err != nil {
		return problem(path, err)
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	err = cmp.Or(err, temp.Sync(), temp.Close())
	if err == nil {
		err = os.Rename(temp.Name(), path)
	}
	if err != nil {
		return problem(path, err)
	}
	return nil
}

func address(text string) (string, error) {
	text = strings.TrimSpace(text)
	if text != "" && !strings.Contains(text, "://") {
		text = "http://" + text
	}
	u, err := url.Parse(text)
	if err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("%q is not a server address; one looks like http://127.0.0.1:11434/v1", text)
	}
	return strings.TrimRight(text, "/"), nil
}

// Like the engine, straight to the server: a local model is not behind a proxy.
var client = &http.Client{Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}, Timeout: 10 * time.Second}

func (l *Local) Probe(ctx context.Context, text string) Server {
	base, err := address(text)
	if err != nil {
		return Server{Error: err.Error()}
	}
	request, err := http.NewRequestWithContext(ctx, "GET", base+"/models", nil)
	if err != nil {
		return Server{Error: err.Error()}
	}
	key := os.Getenv("UNTILDONE_API_KEY")
	if file := l.fromUser("api-key-file"); key == "" && file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return Server{WantsKey: true, Error: "The file with the key cannot be read: " + problem(file, err).Error()}
		}
		key = strings.TrimSpace(string(data))
	}
	if key != "" {
		request.Header.Set("Authorization", "Bearer "+key)
	}
	answer, err := client.Do(request)
	if err != nil {
		var timeout interface{ Timeout() bool }
		switch {
		case ctx.Err() == context.Canceled:
			return Server{Error: "stopped"}
		case errors.Is(err, syscall.ECONNREFUSED):
			return Server{Error: "No model server answers at " + base + ". Is it started?"}
		case errors.As(err, &timeout) && timeout.Timeout():
			return Server{Error: "The server at " + base + " does not answer in time."}
		}
		var inner *url.Error
		if errors.As(err, &inner) {
			err = inner.Err
		}
		return Server{Error: "No connection to " + base + ": " + clip(err.Error(), 160)}
	}
	defer answer.Body.Close()
	switch answer.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return Server{WantsKey: true, Error: "The server at " + base + " wants a key. Write api-key-file = PATH into ~/.config/untildone/config, or set UNTILDONE_API_KEY before you open this screen."}
	case http.StatusNotFound:
		if strings.HasSuffix(base, "/v1") {
			return Server{Error: "Something answers at " + base + ", but it has no list of models."}
		}
		return Server{Error: "Something answers at " + base + ", but it has no list of models. The address mostly ends in /v1."}
	default:
		return Server{Error: "The server at " + base + " answers with an error (" + answer.Status + "). It may still be loading."}
	}
	data, _ := io.ReadAll(io.LimitReader(answer.Body, 4<<20))
	r, ok := decodeRow(data)
	if !ok {
		return Server{Error: "Something answers at " + base + ", but it is not a model server."}
	}
	server := Server{Up: true}
	for _, m := range r.rows("data") {
		if name := m.str("id"); name != "" {
			server.Models = append(server.Models, name)
		}
	}
	return server
}
