package sqlrun

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// Postgres runs a query in its own transaction: read-only unless write is
// set, in which case it commits. A read-only query is rolled back, so even
// a function with side effects leaves nothing behind.
func Postgres(ctx context.Context, conn, query string, params []any, write bool) (*Rows, error) {
	// Neither net/url's message nor pgx's is shown: both can quote the string.
	unread := errors.New("the connection string could not be read; check its form (postgres://user:password@host:port/db), and percent-encode special characters in the password (@ is %40)")
	addr, err := encodeURL(conn)
	if err != nil {
		return nil, unread
	}
	cfg, err := pgx.ParseConfig(addr)
	// A host with an @ in it is the end of a password that wasn't encoded,
	// and the errors below name the host.
	if err != nil || strayAt(cfg) {
		return nil, unread
	}
	// The extended protocol takes one statement per query, so a read-only
	// step can't
	// end its read-only transaction with COMMIT and go on writing, even when
	// the connection string asks for the simple protocol. Unnamed statements
	// still work through pgbouncer.
	cfg.DefaultQueryExecMode = pgx.QueryExecModeDescribeExec
	c, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("could not connect to the database at %s:%d: %s", cfg.Host, cfg.Port, pgMessage(err))
	}
	defer c.Close(context.Background())

	mode := pgx.ReadOnly
	if write {
		mode = pgx.ReadWrite
	}
	tx, err := c.BeginTx(ctx, pgx.TxOptions{AccessMode: mode})
	if err != nil {
		return nil, fmt.Errorf("could not start a transaction: %s", pgMessage(err))
	}
	defer tx.Rollback(context.Background()) //nolint:errcheck // a no-op after Commit

	rs, err := tx.Query(ctx, query, params...)
	if err != nil {
		return nil, queryError(err, write)
	}
	out := &Rows{}
	for _, f := range rs.FieldDescriptions() {
		out.Columns = append(out.Columns, f.Name)
	}
	for rs.Next() {
		if len(out.Values) >= MaxScan {
			rs.Close()
			return nil, fmt.Errorf("the query returned more than %d rows; narrow it with WHERE or LIMIT", MaxScan)
		}
		vals, err := rs.Values()
		if err != nil {
			return nil, queryError(err, write)
		}
		row := make([]any, len(vals))
		for i, v := range vals {
			row[i] = toJSON(v)
		}
		out.Values = append(out.Values, row)
	}
	if err := rs.Err(); err != nil {
		return nil, queryError(err, write)
	}
	out.Affected = int(rs.CommandTag().RowsAffected())
	if write {
		if err := tx.Commit(ctx); err != nil {
			return nil, fmt.Errorf("could not commit the write: %s", pgMessage(err))
		}
	}
	return out, nil
}

// encodeURL writes a postgres:// address so that pgx reads it the way
// net/url does: the last @ ends the password, not the first, a + in an
// option is a space, an option's value may hold a bare =, and a # starts a
// fragment that is ignored. An address net/url can't read is refused, since
// pgx could take part of its password for the host. The host=... form is
// left as it is.
func encodeURL(conn string) (string, error) {
	if !strings.HasPrefix(conn, "postgres://") && !strings.HasPrefix(conn, "postgresql://") {
		return conn, nil
	}
	u, err := url.Parse(conn)
	if err != nil {
		return "", err
	}
	u.Fragment, u.RawFragment = "", ""
	u.Path, u.RawPath = "/"+strings.TrimLeft(u.Path, "/"), ""
	q := u.Query()
	for k, v := range q {
		q[k] = v[:1] // the first of a repeated option counts
	}
	u.RawQuery = strings.ReplaceAll(q.Encode(), "+", "%20")
	return u.String(), nil
}

// strayAt says whether any host pgx would try has an @ in it.
func strayAt(cfg *pgx.ConnConfig) bool {
	for _, f := range cfg.Fallbacks {
		if strings.Contains(f.Host, "@") {
			return true
		}
	}
	return strings.Contains(cfg.Host, "@")
}

// queryError explains a failed query, and says how to write on purpose
// when a read-only query tried to change data.
func queryError(err error, write bool) error {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "25006" && !write { // read_only_sql_transaction
		return errors.New("the query tried to change data, and sql steps are read-only; set \"write\": true on the step to write on purpose")
	}
	return fmt.Errorf("the query failed: %s", pgMessage(err))
}

// pgMessage is the database's own message without connection details.
func pgMessage(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		msg := pe.Message
		if pe.Detail != "" {
			msg += " (" + pe.Detail + ")"
		}
		return msg + " [" + pe.Code + "]"
	}
	var ce *pgconn.ConnectError
	if errors.As(err, &ce) {
		if u := errors.Unwrap(ce); u != nil {
			return u.Error()
		}
		return "connection refused or timed out"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return fmt.Sprintf("it took longer than %s", QueryTimeout)
	}
	return err.Error()
}

// toJSON turns a value pgx decoded into a plain JSON value, so checks and
// pages treat every column type the same way.
func toJSON(v any) any {
	switch x := v.(type) {
	case nil, string, bool, float64:
		return x
	case float32:
		// A real column: its shortest decimal, so 0.1 stays 0.1 and is
		// not widened to 0.10000000149011612.
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return f
		}
		return json.Number(strconv.FormatFloat(f, 'g', -1, 32))
	case int8, int16, int32, int64, int, uint32, uint64:
		// Kept exact: a bigint past 2^53 would round as a float64.
		return json.Number(fmt.Sprint(x))
	case time.Time:
		return x.UTC().Format(time.RFC3339Nano)
	case [16]byte: // uuid
		h := hex.EncodeToString(x[:])
		return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
	case []byte:
		return "\\x" + hex.EncodeToString(x)
	case pgtype.Numeric:
		if !x.Valid {
			return nil
		}
		if x.NaN {
			return "NaN"
		}
		if x.InfinityModifier != pgtype.Finite {
			return "Infinity"
		}
		r := new(big.Rat).SetInt(x.Int)
		e := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(abs(x.Exp))), nil)
		if x.Exp >= 0 {
			r.Mul(r, new(big.Rat).SetInt(e))
			return json.Number(r.FloatString(0))
		}
		r.Quo(r, new(big.Rat).SetInt(e))
		return json.Number(r.FloatString(int(-x.Exp))) // exact, like the column
	case netip.Prefix:
		return x.String()
	case netip.Addr:
		return x.String()
	case time.Duration:
		return x.String()
	case pgtype.Interval:
		b, _ := x.Value()
		return fmt.Sprint(b)
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			out[k] = toJSON(val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, val := range x {
			out[i] = toJSON(val)
		}
		return out
	case fmt.Stringer:
		return x.String()
	}
	// Anything else that marshals to JSON keeps that shape.
	if b, err := json.Marshal(v); err == nil {
		var out any
		if json.Unmarshal(b, &out) == nil {
			return out
		}
	}
	return fmt.Sprint(v)
}

func abs(n int32) int32 {
	if n < 0 {
		return -n
	}
	return n
}
