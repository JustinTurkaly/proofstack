package store

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"

	"github.com/JustinTurkaly/proofstack/internal/storeplugin"
)

// pluginKind is the store plugin a component's address names: its scheme,
// when no built-in store takes it and envstack-store-SCHEME is on PATH.
func pluginKind(ctx context.Context, c Component) (*storeplugin.Plugin, error) {
	if c.kind() != "" {
		return nil, nil
	}
	u, err := url.Parse(c.URL)
	if err != nil || !storeplugin.Valid(u.Scheme) {
		return nil, nil
	}
	p, err := storeplugin.Find(ctx, u.Scheme)
	if errors.Is(err, storeplugin.ErrNotFound) {
		return nil, nil
	}
	return p, err
}

// pluginStore is a store a plugin on PATH runs.
type pluginStore struct {
	name, url, path string
	p               *storeplugin.Plugin
}

func (s *pluginStore) Name() string { return s.name }
func (s *pluginStore) Kind() string { return s.p.Name }

func (s *pluginStore) req() storeplugin.Request {
	return storeplugin.Request{URL: s.url, Path: s.path}
}

func (s *pluginStore) Insert(ctx context.Context, rec Record) (Record, error) {
	r := s.req()
	r.Record = rec
	kept, err := s.p.Insert(ctx, r)
	return kept, s.wrap(err)
}

func (s *pluginStore) Clear(ctx context.Context) error {
	return s.wrap(s.p.Clear(ctx, s.req()))
}

func (s *pluginStore) Schema(ctx context.Context) (*Schema, error) {
	sc, err := s.p.Schema(ctx, s.req())
	if err != nil {
		return nil, s.wrap(err)
	}
	// The two Schema types hold the same JSON.
	b, err := json.Marshal(sc)
	if err != nil {
		return nil, err
	}
	var out Schema
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, err
	}
	if out.Store == "" {
		out.Store = s.name
	}
	return &out, nil
}

// wrap turns a plugin's errors into the store errors the commands know.
func (s *pluginStore) wrap(err error) error {
	var no *storeplugin.RefusedError
	var un *storeplugin.UnsupportedError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &no):
		return &RefusedError{Store: s.name, Err: errors.New(no.Message), Field: no.Field}
	case errors.As(err, &un):
		return &UnsupportedError{Store: s.name, Why: err.Error()}
	}
	return err
}
