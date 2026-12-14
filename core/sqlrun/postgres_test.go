package sqlrun

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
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
