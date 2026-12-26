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

func (l *Local) Settings() Settings {
	s := Settings{URL: cmp.Or(os.Getenv("UNTILDONE_URL"), "http://127.0.0.1:11434/v1"), Model: os.Getenv("UNTILDONE_MODEL"), Hours: 1}
	if r, ok := decodeRow(small(l.settingsPath())); ok {
		s.URL = cmp.Or(r.str("url"), s.URL)
		if model, ok := r["model"].(string); ok {
			s.Model = model
		}
		if hours := r.num("hours"); hours > 0 {
			s.Hours = hours
		}
		s.ServerCmd = r.str("server_cmd")
	}
	return s
}

func (l *Local) Save(s Settings) error {
	address, err := address(s.URL)
	if err != nil {
		return err
	}
	if !(s.Hours > 0) || math.IsInf(s.Hours, 0) {
		return errors.New("the hours for one turn must be more than 0, for example 1 or 0.5")
	}
	s.URL, s.Model, s.ServerCmd = address, strings.TrimSpace(s.Model), strings.TrimSpace(s.ServerCmd)
	data, err := json.MarshalIndent(s, "", " ")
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
	if key := os.Getenv("UNTILDONE_API_KEY"); key != "" {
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
		return Server{Error: "The server at " + base + " wants an API key. Set UNTILDONE_API_KEY before you start this program."}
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
