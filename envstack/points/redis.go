package points

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"strconv"

	"github.com/JustinTurkaly/proofstack/internal/resp"
)

type redisKey struct {
	Key   string `json:"key"`   // base64
	Value string `json:"value"` // base64 of DUMP
	TTL   int64  `json:"ttl_ms"`
}

func redisSave(ctx context.Context, raw, file string) (int, error) {
	rc, err := resp.Dial(ctx, raw)
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	keys := []redisKey{}
	cursor := "0"
	for {
		v, err := rc.Do("SCAN", cursor, "COUNT", "1000")
		if err != nil {
			return 0, err
		}
		arr, ok := v.([]any)
		if !ok || len(arr) != 2 {
			return 0, errors.New("unexpected SCAN reply")
		}
		cursor, _ = arr[0].(string)
		names, _ := arr[1].([]any)
		for _, x := range names {
			k, _ := x.(string)
			d, err := rc.Do("DUMP", k)
			if err != nil {
				return 0, err
			}
			if d == nil {
				continue // gone since SCAN
			}
			t, err := rc.Do("PTTL", k)
			if err != nil {
				return 0, err
			}
			ttl, _ := t.(int64)
			if ttl == -2 {
				continue // expired since DUMP
			}
			if ttl < 0 {
				ttl = 0
			}
			keys = append(keys, redisKey{Key: base64.StdEncoding.EncodeToString([]byte(k)),
				Value: base64.StdEncoding.EncodeToString([]byte(d.(string))), TTL: ttl})
		}
		if cursor == "0" {
			break
		}
	}
	b, err := json.Marshal(keys)
	if err != nil {
		return 0, err
	}
	return len(keys), os.WriteFile(file, b, 0o600)
}

func redisRestore(ctx context.Context, raw, file string) (int, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return 0, err
	}
	var keys []redisKey
	if err := json.Unmarshal(b, &keys); err != nil {
		return 0, err
	}
	rc, err := resp.Dial(ctx, raw)
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	if _, err := rc.Do("FLUSHDB"); err != nil {
		return 0, err
	}
	for _, k := range keys {
		kb, err1 := base64.StdEncoding.DecodeString(k.Key)
		vb, err2 := base64.StdEncoding.DecodeString(k.Value)
		if err := errors.Join(err1, err2); err != nil {
			return 0, err
		}
		if _, err := rc.Do("RESTORE", string(kb), strconv.FormatInt(k.TTL, 10), string(vb), "REPLACE"); err != nil {
			return 0, err
		}
	}
	return len(keys), nil
}
