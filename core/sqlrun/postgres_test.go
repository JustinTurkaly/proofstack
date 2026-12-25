package sqlrun

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// TestEnv names a Postgres connection string for the tests that need a
// real database. CI sets it; without it they are skipped.
const TestEnv = "PROOFSTACK_TEST_POSTGRES"

func testDB(t *testing.T) string {
	t.Helper()
	c := os.Getenv(TestEnv)
	if c == "" {
		t.Skipf("set %s to a Postgres connection string to run this", TestEnv)
	}
	return c
}

func TestPostgresReadOnlyByDefault(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	table := fmt.Sprintf("proofstack_ro_%d", time.Now().UnixNano())
	_, err := Postgres(ctx, db, "create table "+table+" (id int)", nil, false)
	if err == nil || !strings.Contains(err.Error(), `"write": true`) {
		t.Fatalf("a write in a read-only step: %v", err)
	}
	if _, err := Postgres(ctx, db, "create table "+table+" (id int, name text)", nil, true); err != nil {
		t.Fatalf("a write with write true: %v", err)
	}
	defer Postgres(ctx, db, "drop table "+table, nil, true)
	r, err := Postgres(ctx, db, "insert into "+table+" values (1, 'a'), (2, 'b')", nil, true)
	if err != nil || r.Count() != 2 {
		t.Fatalf("insert: %v, %+v", err, r)
	}
	r, err = Postgres(ctx, db, "select id, name from "+table+" where id > $1 order by id", []any{int64(0)}, false)
	if err != nil || r.Count() != 2 || r.Values[1][1] != "b" {
		t.Fatalf("read back: %v, %+v", err, r)
	}
}

func TestPostgresValues(t *testing.T) {
	db := testDB(t)
	r, err := Postgres(context.Background(), db, `select 1::int as i, 2::bigint as b, 1.5::numeric as n, 2.25::float8 as f,
		'x'::text as t, true as ok, null::text as nothing, '{"a":[1,"b"]}'::jsonb as j,
		'2026-01-02T03:04:05Z'::timestamptz as ts, 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11'::uuid as u,
		array[1,2]::int[] as arr`, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for k, c := range r.Columns {
		got[c] = r.Values[0][k]
	}
	want := map[string]string{
		"i": "1", "b": "2", "n": "1.5", "f": "2.25", "t": "x", "ok": "true", "nothing": "<nil>",
		"ts": "2026-01-02T03:04:05Z", "u": "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11", "arr": "[1 2]", "j": "map[a:[1 b]]",
	}
	for c, w := range want {
		if g := fmt.Sprint(got[c]); g != w {
			t.Errorf("%s is %s (%T), want %s", c, g, got[c], w)
		}
	}
}

func TestPostgresBadPasswordNotQuoted(t *testing.T) {
	_, err := Postgres(context.Background(), "postgres://u:sekret-pw@127.0.0.1:1/db?connect_timeout=2", "select 1", nil, false)
	if err == nil || strings.Contains(err.Error(), "sekret-pw") {
		t.Errorf("error %v", err)
	}
	_, err = Postgres(context.Background(), "postgres://u:sekret-pw@[bad", "select 1", nil, false)
	if err == nil || strings.Contains(err.Error(), "sekret-pw") {
		t.Errorf("parse error %v", err)
	}
}

func TestPostgresReadOnlyCannotCommitItsWayOut(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	table := fmt.Sprintf("proofstack_escape_%d", time.Now().UnixNano())
	sep := "?"
	if strings.Contains(db, "?") {
		sep = "&"
	}
	// The simple protocol would run all three statements, the COMMIT ending
	// the read-only transaction before the CREATE.
	simple := db + sep + "default_query_exec_mode=simple_protocol"
	for _, q := range []string{
		"commit; create table " + table + " (x int); select 1",
		"commit",
	} {
		_, _ = Postgres(ctx, simple, q, nil, false)
	}
	_, _ = Postgres(ctx, simple, "create table "+table+" (x int)", nil, false)
	r, err := Postgres(ctx, db, "select count(*) as n from pg_tables where tablename = $1", []any{table}, false)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(r.Values[0][0]) != "0" {
		Postgres(ctx, db, "drop table "+table, nil, true) //nolint:errcheck
		t.Fatalf("a read-only step created table %s", table)
	}
}

func TestPostgresBigintsStayExact(t *testing.T) {
	db := testDB(t)
	r, err := Postgres(context.Background(), db, "select 9007199254740993::bigint as id, 12345678901234567890.25::numeric as n", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if g := Text(r.Values[0][0]); g != "9007199254740993" {
		t.Errorf("bigint came back as %s", g)
	}
	if g := Text(r.Values[0][1]); g != "12345678901234567890.25" {
		t.Errorf("numeric came back as %s", g)
	}
	if res := Expect(plan.Expect{Subject: "row", Row: intp(0), Column: "id", Op: "equals", Value: json.RawMessage(`9007199254740992`)}, r, run.NewMasker(nil)); res.Status == run.Passed {
		t.Error("9007199254740993 equals 9007199254740992")
	}
	if res := Expect(plan.Expect{Subject: "row", Row: intp(0), Column: "id", Op: "equals", Value: json.RawMessage(`9007199254740993`)}, r, run.NewMasker(nil)); res.Status != run.Passed {
		t.Errorf("the exact bigint did not match: %+v", res)
	}
}

// A real (float4) column compares by its shortest decimal, as written.
func TestPostgresRealComparesAsWritten(t *testing.T) {
	db := testDB(t)
	r, err := Postgres(context.Background(), db, "select 0.1::float4 as r, 0.1::float8 as d", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, col := range []string{"r", "d"} {
		for op, want := range map[string]string{"equals": run.Passed, "at_most": run.Passed, "greater_than": run.Failed} {
			res := Expect(plan.Expect{Subject: "row", Row: intp(0), Column: col, Op: op, Value: json.RawMessage(`0.1`)}, r, run.NewMasker(nil))
			if res.Status != want {
				t.Errorf("%s %s 0.1: %s (actual %s)", col, op, res.Status, res.Actual)
			}
		}
	}
}

// An @ in a password that isn't written as %40 still connects to the right
// host, and never puts the end of the password in an error.
func TestPostgresAtInPassword(t *testing.T) {
	for _, tc := range []struct{ conn, want string }{
		{"postgres://app:hunter@S3cr@127.0.0.1:1/x", "could not connect to the database at 127.0.0.1:1"},
		{"postgres://app:hunter%40S3cr@127.0.0.1:1/x", "could not connect to the database at 127.0.0.1:1"},
		{"postgres://app:hunt#er@S3cr@127.0.0.1:1/x", "could not be read"},
		{"postgres://app:a^b@S3cr/x@127.0.0.1:1/x", "could not be read"},
		{"postgres://app:hunt#er@S3cr@127.0.0.1:1,127.0.0.1:2/x", "could not be read"},
	} {
		_, err := Postgres(context.Background(), tc.conn, "select 1", nil, false)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got %v, want %q", tc.conn, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "S3cr") {
			t.Errorf("%s: the error shows part of the password: %v", tc.conn, err)
		}
	}
}

// TestEncodeURL checks what pgx makes of each address, not just its text.
func TestEncodeURL(t *testing.T) {
	for _, tc := range []struct{ in, host, password, db, options string }{
		{"postgres://a:b@c@h:1/d?options=-c+search_path%3Dx", "h", "b@c", "d", "-c search_path=x"},
		{"postgres://a:b@h/d?options=-csearch_path=x&options=no", "h", "b", "d", "-csearch_path=x"},
		{"postgres:///d?host=/tmp&user=u&password=a+b", "/tmp", "a b", "d", ""},
		{"postgresql://a:b%2Fc%25@[::1]:1//d%20e#frag", "::1", "b/c%", "d e", ""},
		{"postgres://a:b@h1:1,h2:2/d", "h1", "b", "d", ""},
		{"host=h user=a password=a+b@c dbname=d", "h", "a+b@c", "d", ""},
	} {
		addr, err := encodeURL(tc.in)
		if err != nil {
			t.Errorf("%s: %v", tc.in, err)
			continue
		}
		cfg, err := pgx.ParseConfig(addr)
		if err != nil {
			t.Errorf("%s: %v", tc.in, err)
			continue
		}
		if cfg.Host != tc.host || cfg.Password != tc.password || cfg.Database != tc.db || cfg.RuntimeParams["options"] != tc.options {
			t.Errorf("%s: read as host %q, password %q, db %q, options %q", tc.in, cfg.Host, cfg.Password, cfg.Database, cfg.RuntimeParams["options"])
		}
	}
}
