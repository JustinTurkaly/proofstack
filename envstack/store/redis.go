package store

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"

	"github.com/JustinTurkaly/proofstack/envstack/resp"
)

// redisStore is the keys of one Redis database that match a pattern.
type redisStore struct {
	name, url, pattern string
}

func (s *redisStore) Name() string { return s.name }
func (s *redisStore) Kind() string { return "redis" }

func (s *redisStore) match() string {
	if s.pattern == "" {
		return "*"
	}
	return s.pattern
}

func (s *redisStore) dial(ctx context.Context) (*resp.Conn, error) {
	c, err := resp.Dial(ctx, s.url)
	if err != nil {
		return nil, &UnreachableError{Store: s.name, Err: err}
	}
	return c, nil
}

// Insert writes {key, value, ttl_ms}: a string value as a string, an
// object as a hash, a list as a set.
func (s *redisStore) Insert(ctx context.Context, rec Record) (Record, error) {
	key, _ := rec["key"].(string)
	if key == "" {
		return nil, &RefusedError{Store: s.name, Err: errors.New(`a Redis record needs "key", a string`)}
	}
	for k := range rec {
		if k != "key" && k != "value" && k != "ttl_ms" {
			return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("a Redis record has key, value and ttl_ms, not %s", k)}
		}
	}
	c, err := s.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	if _, err := c.Do("DEL", key); err != nil {
		return nil, err
	}
	switch v := rec["value"].(type) {
	case map[string]any:
		args := []string{"HSET", key}
		for _, f := range sortedKeys(v) {
			args = append(args, f, scalar(v[f]))
		}
		if len(v) > 0 {
			_, err = c.Do(args...)
		}
	case []any:
		args := []string{"SADD", key}
		for _, m := range v {
			args = append(args, scalar(m))
		}
		if len(v) > 0 {
			_, err = c.Do(args...)
		}
	default:
		_, err = c.Do("SET", key, scalar(v))
	}
	if err != nil {
		return nil, &RefusedError{Store: s.name, Err: err}
	}
	if ttl, ok := rec["ttl_ms"].(float64); ok && ttl > 0 {
		if _, err := c.Do("PEXPIRE", key, strconv.FormatInt(int64(ttl), 10)); err != nil {
			return nil, err
		}
	}
	return rec, nil
}

func scalar(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

func (s *redisStore) keys(c *resp.Conn) ([]string, error) {
	var out []string
	cursor := "0"
	for {
		v, err := c.Do("SCAN", cursor, "MATCH", s.match(), "COUNT", "1000")
		if err != nil {
			return nil, err
		}
		arr, ok := v.([]any)
		if !ok || len(arr) != 2 {
			return nil, errors.New("unexpected SCAN reply")
		}
		cursor, _ = arr[0].(string)
		names, _ := arr[1].([]any)
		for _, n := range names {
			if k, ok := n.(string); ok {
				out = append(out, k)
			}
		}
		if cursor == "0" {
			break
		}
	}
	sort.Strings(out)
	return out, nil
}

// Clear deletes the keys that match the pattern.
func (s *redisStore) Clear(ctx context.Context) error {
	c, err := s.dial(ctx)
	if err != nil {
		return err
	}
	defer c.Close()
	keys, err := s.keys(c)
	if err != nil {
		return err
	}
	for _, k := range keys {
		if _, err := c.Do("DEL", k); err != nil {
			return err
		}
	}
	return nil
}

// Schema lists the keys that match, each with its Redis type, up to 100.
func (s *redisStore) Schema(ctx context.Context) (*Schema, error) {
	c, err := s.dial(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	keys, err := s.keys(c)
	if err != nil {
		return nil, err
	}
	sc := &Schema{Store: s.name, Kind: "redis", Key: []string{"key"}, Fields: []*Field{}, References: []*Ref{},
		Note: fmt.Sprintf("keys matching %s: %d", s.match(), len(keys))}
	if len(keys) > 100 {
		keys = keys[:100]
		sc.Note += ", the first 100 shown"
	}
	for _, k := range keys {
		t, err := c.Do("TYPE", k)
		if err != nil {
			return nil, err
		}
		ts, _ := t.(string)
		sc.Fields = append(sc.Fields, &Field{Name: k, Type: ts})
	}
	return sc, nil
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
