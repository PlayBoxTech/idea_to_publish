package main

import (
	"fmt"
	"maps"
	"slices"
	"sync"

	"ideatopress/internal/settings"
)

// Book Options: settings for the open book only. A value is looked up in
// the book first, then the App Options, then the built-in default (see
// CLAUDE.md, Options). Only options marked Book in internal/settings can be
// set for a book.

// bookOpts holds the open book's own values (read when it opens).
type bookOpts struct {
	mu     sync.Mutex
	values map[string]any
}

func (o *bookOpts) set(v map[string]any) {
	o.mu.Lock()
	o.values = v
	o.mu.Unlock()
}

func (o *bookOpts) get() map[string]any {
	o.mu.Lock()
	defer o.mu.Unlock()
	return maps.Clone(o.values)
}

// loadBookOptions reads the open book's own values; a.mu must be held.
func (a *App) loadBookOptions() {
	if a.book == nil {
		a.bookOpts.set(nil)
		return
	}
	stored, err := a.book.Options()
	if err != nil {
		stored = nil
	}
	a.bookOpts.set(settings.DecodeBook(stored))
}

// options returns every option's value for the open book: its own value
// if it has one, else the App Options' (or the default).
func (a *App) options() map[string]any {
	all := a.settings.All()
	maps.Copy(all, a.bookOpts.get())
	return all
}

func (a *App) optString(name string) string { v, _ := a.options()[name].(string); return v }
func (a *App) optInt(name string) int       { v, _ := a.options()[name].(int); return v }
func (a *App) optBool(name string) bool     { v, _ := a.options()[name].(bool); return v }

// BookOptionsInfo is what the Book Options window shows.
type BookOptionsInfo struct {
	Title string         `json:"title"`
	Own   map[string]any `json:"own"`   // the book's own values
	App   map[string]any `json:"app"`   // the App Options, for the rest
	Names []string       `json:"names"` // the options a book can set
}

// BookOptions returns the open book's own option values, and the App
// Options it follows for the rest.
func (a *App) BookOptions() (*BookOptionsInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return nil, errNoBook
	}
	m, err := a.book.Meta()
	if err != nil {
		return nil, err
	}
	own := a.bookOpts.get()
	if own == nil {
		own = map[string]any{}
	}
	return &BookOptionsInfo{Title: m.Title, Own: own, App: a.settings.All(), Names: settings.BookOptions()}, nil
}

// SetBookOptions replaces the open book's own option values: options left
// out follow the App Options again. Nothing is saved if any value is
// invalid or not an option a book can set.
func (a *App) SetBookOptions(values map[string]any) error {
	names := settings.BookOptions()
	stored := map[string]string{}
	clean := map[string]any{}
	for name, v := range values {
		if !slices.Contains(names, name) {
			return fmt.Errorf("%s can only be set in App Options", name)
		}
		c, err := settings.Check(name, v)
		if err != nil {
			return err
		}
		clean[name] = c
		stored[name] = settings.Encode(c)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.book == nil {
		return errNoBook
	}
	if err := a.book.SetOptions(stored); err != nil {
		return err
	}
	a.bookOpts.set(clean)
	return nil
}
