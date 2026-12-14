package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// pgStore is one Postgres table.
type pgStore struct {
	name, comp, url string // url names the table's database
	rel             string // the quoted table, schema-qualified
	cols            []*Field
}

func (s *pgStore) Name() string { return s.name }
func (s *pgStore) Kind() string { return "postgres" }

func pgDial(ctx context.Context, raw, db string) (*pgx.Conn, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if db != "" {
		u.Path = "/" + db
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return pgx.Connect(ctx, u.String())
}

// pgTables lists every table in the server's user databases, as
// db.table, or db.schema.table outside schema public.
func pgTables(ctx context.Context, c Component) ([]string, error) {
	conn, err := pgDial(ctx, c.URL, "")
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(ctx, `SELECT datname FROM pg_database
		WHERE NOT datistemplate AND datallowconn AND datname <> 'postgres' AND position('__es_' in datname) = 0
		ORDER BY datname`)
	var dbs []string
	if err == nil {
		dbs, err = pgx.CollectRows(rows, pgx.RowTo[string])
	}
	conn.Close(context.Background())
	if err != nil {
		return nil, err
	}
	var out []string
	for _, db := range dbs {
		dc, err := pgDial(ctx, c.URL, db)
		if err != nil {
			return nil, err
		}
		rows, err := dc.Query(ctx, `SELECT CASE WHEN table_schema = 'public' THEN '' ELSE table_schema || '.' END || table_name
			FROM information_schema.tables
			WHERE table_type = 'BASE TABLE' AND table_schema NOT IN ('pg_catalog', 'information_schema')
			ORDER BY 1`)
		var ts []string
		if err == nil {
			ts, err = pgx.CollectRows(rows, pgx.RowTo[string])
		}
		dc.Close(context.Background())
		if err != nil {
			return nil, err
		}
		for _, t := range ts {
			out = append(out, db+"."+t)
		}
	}
	return out, nil
}

func openPostgres(ctx context.Context, c Component, name, path string) (Store, error) {
	parts := strings.Split(path, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return nil, &NotFoundError{Name: name, Why: "a Postgres store is " + c.Name + ".DATABASE.TABLE, or " + c.Name + ".DATABASE.SCHEMA.TABLE"}
	}
	db, rest := parts[0], parts[1:]
	if len(rest) == 1 {
		rest = []string{"public", rest[0]}
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return nil, err
	}
	u.Path = "/" + db
	return &pgStore{name: name, comp: c.Name + "." + db, url: u.String(), rel: pgx.Identifier(rest).Sanitize()}, nil
}

func (s *pgStore) conn(ctx context.Context) (*pgx.Conn, error) {
	c, err := pgDial(ctx, s.url, "")
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "3D000" {
		return nil, &NotFoundError{Name: s.name, Why: "the server has no such database; envstack data stores lists the tables"}
	}
	if err != nil {
		return nil, &UnreachableError{Store: s.name, Err: err}
	}
	return c, nil
}

// exists refuses a table the database doesn't have.
func (s *pgStore) exists(ctx context.Context, c *pgx.Conn) error {
	var ok bool
	if err := c.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", s.rel).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return &NotFoundError{Name: s.name, Why: "the database has no table " + s.rel + "; envstack data stores lists the tables"}
	}
	return nil
}

func (s *pgStore) Schema(ctx context.Context) (*Schema, error) {
	c, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close(context.Background())
	return s.schema(ctx, c)
}

func (s *pgStore) schema(ctx context.Context, c *pgx.Conn) (*Schema, error) {
	if err := s.exists(ctx, c); err != nil {
		return nil, err
	}
	sc := &Schema{Store: s.name, Kind: "postgres", Key: []string{}, Fields: []*Field{}, References: []*Ref{}}
	rows, err := c.Query(ctx, `SELECT a.attname, format_type(a.atttypid, a.atttypmod), NOT a.attnotnull,
			CASE WHEN a.attidentity <> '' OR a.attgenerated <> '' THEN 'generated'
			     ELSE coalesce(pg_get_expr(d.adbin, d.adrelid), '') END,
			coalesce((SELECT array_agg(e.enumlabel::text ORDER BY e.enumsortorder) FROM pg_enum e WHERE e.enumtypid = a.atttypid), '{}')
		FROM pg_attribute a LEFT JOIN pg_attrdef d ON d.adrelid = a.attrelid AND d.adnum = a.attnum
		WHERE a.attrelid = $1::regclass AND a.attnum > 0 AND NOT a.attisdropped ORDER BY a.attnum`, s.rel)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		f := &Field{}
		if err := rows.Scan(&f.Name, &f.Type, &f.Nullable, &f.Default, &f.Enum); err != nil {
			return nil, err
		}
		if len(f.Enum) == 0 {
			f.Enum = nil
		}
		sc.Fields = append(sc.Fields, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	key, err := c.Query(ctx, `SELECT a.attname FROM pg_index i
		JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY (i.indkey)
		WHERE i.indrelid = $1::regclass AND i.indisprimary ORDER BY array_position(i.indkey, a.attnum)`, s.rel)
	if err == nil {
		sc.Key, err = pgx.CollectRows(key, pgx.RowTo[string])
	}
	if err != nil {
		return nil, err
	}
	refs, err := c.Query(ctx, `SELECT c.confrelid::regclass::text,
			(SELECT array_agg(a.attname::text ORDER BY k.n) FROM unnest(c.conkey) WITH ORDINALITY k(num, n)
			 JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = k.num),
			(SELECT array_agg(a.attname::text ORDER BY k.n) FROM unnest(c.confkey) WITH ORDINALITY k(num, n)
			 JOIN pg_attribute a ON a.attrelid = c.confrelid AND a.attnum = k.num)
		FROM pg_constraint c WHERE c.conrelid = $1::regclass AND c.contype = 'f' ORDER BY c.conname`, s.rel)
	if err != nil {
		return nil, err
	}
	for refs.Next() {
		r := &Ref{}
		var to string
		if err := refs.Scan(&to, &r.Fields, &r.To); err != nil {
			return nil, err
		}
		r.Store = s.comp + "." + strings.ReplaceAll(to, `"`, "")
		sc.References = append(sc.References, r)
	}
	if err := refs.Err(); err != nil {
		return nil, err
	}
	checks, err := c.Query(ctx, `SELECT a.attname, pg_get_constraintdef(c.oid) FROM pg_constraint c
		JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
		WHERE c.conrelid = $1::regclass AND c.contype = 'c' AND array_length(c.conkey, 1) = 1 ORDER BY c.conname`, s.rel)
	if err != nil {
		return nil, err
	}
	for checks.Next() {
		var col, def string
		if err := checks.Scan(&col, &def); err != nil {
			return nil, err
		}
		for _, f := range sc.Fields {
			if f.Name == col && f.Check == "" {
				f.Check = def
			}
		}
	}
	if err := checks.Err(); err != nil {
		return nil, err
	}
	multi, err := c.Query(ctx, `SELECT (SELECT array_agg(a.attname::text ORDER BY a.attnum) FROM pg_attribute a
			WHERE a.attrelid = c.conrelid AND a.attnum = ANY (c.conkey)), pg_get_constraintdef(c.oid)
		FROM pg_constraint c WHERE c.conrelid = $1::regclass AND c.contype = 'c' AND array_length(c.conkey, 1) > 1 ORDER BY c.conname`, s.rel)
	if err != nil {
		return nil, err
	}
	for multi.Next() {
		tc := &TableCheck{}
		if err := multi.Scan(&tc.Fields, &tc.Check); err != nil {
			return nil, err
		}
		sc.Checks = append(sc.Checks, tc)
	}
	return sc, multi.Err()
}

func (s *pgStore) Insert(ctx context.Context, rec Record) (Record, error) {
	c, err := s.conn(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close(context.Background())
	if s.cols == nil {
		sc, err := s.schema(ctx, c)
		if err != nil {
			return nil, err
		}
		s.cols = sc.Fields
	}
	types := map[string]string{}
	for _, f := range s.cols {
		types[f.Name] = f.Type
	}
	var cols, vals []string
	var args []any
	for _, k := range sortedKeys(rec) {
		t, ok := types[k]
		if !ok {
			return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("table %s has no column %s", s.rel, k), Field: k}
		}
		v, err := pgText(rec[k], t)
		if err != nil {
			return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("column %s: %w", k, err), Field: k}
		}
		args = append(args, v)
		cols = append(cols, pgx.Identifier{k}.Sanitize())
		vals = append(vals, fmt.Sprintf("$%d::text::%s", len(args), t))
	}
	q := "INSERT INTO " + s.rel + " AS r DEFAULT VALUES RETURNING to_jsonb(r)"
	if len(cols) > 0 {
		q = "INSERT INTO " + s.rel + " AS r (" + strings.Join(cols, ", ") + ") VALUES (" + strings.Join(vals, ", ") + ") RETURNING to_jsonb(r)"
	}
	var out Record
	if err := c.QueryRow(ctx, q, args...).Scan(&out); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) {
			msg := pe.Message
			if pe.Detail != "" {
				msg += " (" + pe.Detail + ")"
			}
			return nil, &RefusedError{Store: s.name, Err: errors.New(msg), Field: blamed(pe, cols)}
		}
		return nil, err
	}
	return out, nil
}

// blamed names the column a Postgres error is about: the one it names, or
// else the longest column whose name is in the constraint's name or the
// detail, as in campaigns_daily_budget_cents_check.
func blamed(pe *pgconn.PgError, cols []string) string {
	if pe.ColumnName != "" {
		return pe.ColumnName
	}
	hay := pe.ConstraintName + " " + pe.Detail
	best := ""
	for _, c := range cols {
		name := strings.Trim(c, `"`)
		if len(name) > len(best) && strings.Contains(hay, name) {
			best = name
		}
	}
	return best
}

// pgText writes a JSON value as Postgres's text form for type t.
func pgText(v any, t string) (any, error) {
	if t == "json" || t == "jsonb" {
		if v == nil {
			return nil, nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	}
	switch x := v.(type) {
	case nil:
		return nil, nil
	case string:
		return x, nil
	case bool:
		return strconv.FormatBool(x), nil
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case json.Number:
		return x.String(), nil
	case int:
		return strconv.Itoa(x), nil
	case []any:
		if strings.HasSuffix(t, "[]") {
			var b strings.Builder
			b.WriteByte('{')
			for i, e := range x {
				if i > 0 {
					b.WriteByte(',')
				}
				if e == nil {
					b.WriteString("NULL")
					continue
				}
				el, err := pgText(e, strings.TrimSuffix(t, "[]"))
				if err != nil {
					return nil, err
				}
				b.WriteString(`"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(fmt.Sprint(el)) + `"`)
			}
			b.WriteByte('}')
			return b.String(), nil
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// Clear empties the table, and the tables that point at it.
func (s *pgStore) Clear(ctx context.Context) error {
	c, err := s.conn(ctx)
	if err != nil {
		return err
	}
	defer c.Close(context.Background())
	if err := s.exists(ctx, c); err != nil {
		return err
	}
	_, err = c.Exec(ctx, "TRUNCATE "+s.rel+" RESTART IDENTITY CASCADE")
	return err
}
