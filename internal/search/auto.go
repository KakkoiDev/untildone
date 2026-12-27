package search

import (
	"context"
	"errors"
	"sync"
)

// Noter is a Web that may have to change its ways. After a Search, Note says in one sentence for the user what changed and why; "" is
// for no change.
type Noter interface{ Note() string }

// auto asks DuckDuckGo as long as that answers, and GitHub from then on. It remembers this as long as it lives: make one, and keep it.
type auto struct {
	duck *duckDuckGo
	hub  *gitHub

	lock sync.Mutex
	note string
}

func newAuto(w *web, duck *duckDuckGo, hub *gitHub) *auto {
	half := *w
	half.limit /= 2 // when DuckDuckGo says nothing at all, there must be time left to ask GitHub
	duck.web = &half
	return &auto{duck: duck, hub: hub}
}

func (a *auto) Note() string {
	a.lock.Lock()
	defer a.lock.Unlock()
	return a.note
}

// Name is the one that is really in use.
func (a *auto) Name() string {
	if a.Note() != "" {
		return a.hub.Name()
	}
	return a.duck.Name()
}

func (a *auto) Read(ctx context.Context, url string, maxChars int) (string, error) {
	return a.hub.Read(ctx, url, maxChars) // also reads all that is not on GitHub
}

func (a *auto) Search(ctx context.Context, query string, max int) ([]Result, error) {
	query, max, err := prepare(query, max)
	if err != nil {
		return nil, err
	}
	if a.Note() != "" {
		return a.hub.Search(ctx, query, max)
	}
	all, cancel := a.hub.within(ctx)
	defer cancel()
	found, err := a.duck.Search(all, query, max)
	if err == nil || all.Err() != nil {
		return found, err
	}
	why := "DuckDuckGo could not be reached"
	switch {
	case errors.Is(err, ErrBlocked):
		why = "DuckDuckGo refused this network (it does that for some)"
	case errors.Is(err, errForm):
		why = "DuckDuckGo gave an answer that untildone does not understand"
	}
	found, instead := a.hub.Search(all, query, max)
	if instead != nil && !errors.Is(instead, ErrLimit) && !errors.Is(err, ErrBlocked) {
		return nil, err // neither works, so it is the network, and DuckDuckGo gets another chance when that is back
	}
	a.lock.Lock()
	a.note = why + ", so the search looks for projects on GitHub instead"
	a.lock.Unlock()
	return found, instead
}
