package points

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// A small RESP client: enough to dump and restore one Redis database.
type redisConn struct {
	c net.Conn
	r *bufio.Reader
}

func redisDial(ctx context.Context, raw string) (*redisConn, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	host := u.Host
	if u.Port() == "" {
		host = net.JoinHostPort(u.Hostname(), "6379")
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = c.SetDeadline(dl)
	} else {
		_ = c.SetDeadline(time.Now().Add(2 * time.Minute))
	}
	rc := &redisConn{c: c, r: bufio.NewReader(c)}
	if pw, ok := u.User.Password(); ok {
		args := []string{"AUTH", pw}
		if n := u.User.Username(); n != "" && n != "default" {
			args = []string{"AUTH", n, pw}
		}
		if _, err := rc.do(args...); err != nil {
			c.Close()
			return nil, err
		}
	}
	if db := strings.Trim(u.Path, "/"); db != "" && db != "0" {
		if _, err := rc.do("SELECT", db); err != nil {
			c.Close()
			return nil, err
		}
	}
	return rc, nil
}

func (rc *redisConn) do(args ...string) (any, error) {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := io.WriteString(rc.c, b.String()); err != nil {
		return nil, err
	}
	return rc.read()
}

// read returns a string, an int64, nil or a []any.
func (rc *redisConn) read() (any, error) {
	line, err := rc.r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if line == "" {
		return nil, errors.New("empty reply from redis")
	}
	switch line[0] {
	case '+':
		return line[1:], nil
	case '-':
		return nil, errors.New("redis: " + line[1:])
	case ':':
		return strconv.ParseInt(line[1:], 10, 64)
	case '$':
		n, err := strconv.Atoi(line[1:])
		if err != nil || n < 0 {
			return nil, err
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(rc.r, buf); err != nil {
			return nil, err
		}
		return string(buf[:n]), nil
	case '*':
		n, err := strconv.Atoi(line[1:])
		if err != nil || n < 0 {
			return nil, err
		}
		out := make([]any, n)
		for i := range out {
			if out[i], err = rc.read(); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
	return nil, fmt.Errorf("unexpected reply from redis: %q", line)
}

type redisKey struct {
	Key   string `json:"key"`   // base64
	Value string `json:"value"` // base64 of DUMP
	TTL   int64  `json:"ttl_ms"`
}

func redisSave(ctx context.Context, raw, file string) (int, error) {
	rc, err := redisDial(ctx, raw)
	if err != nil {
		return 0, err
	}
	defer rc.c.Close()
	keys := []redisKey{}
	cursor := "0"
	for {
		v, err := rc.do("SCAN", cursor, "COUNT", "1000")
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
			d, err := rc.do("DUMP", k)
			if err != nil {
				return 0, err
			}
			if d == nil {
				continue // gone since SCAN
			}
			t, err := rc.do("PTTL", k)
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
	rc, err := redisDial(ctx, raw)
	if err != nil {
		return 0, err
	}
	defer rc.c.Close()
	if _, err := rc.do("FLUSHDB"); err != nil {
		return 0, err
	}
	for _, k := range keys {
		kb, err1 := base64.StdEncoding.DecodeString(k.Key)
		vb, err2 := base64.StdEncoding.DecodeString(k.Value)
		if err := errors.Join(err1, err2); err != nil {
			return 0, err
		}
		if _, err := rc.do("RESTORE", string(kb), strconv.FormatInt(k.TTL, 10), string(vb), "REPLACE"); err != nil {
			return 0, err
		}
	}
	return len(keys), nil
}
