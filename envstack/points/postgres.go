package points

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"
)

// templateSuffix marks a template database a point made.
const templateSuffix = "__es_"

func templateName(db, point string) (string, error) {
	t := db + templateSuffix + point
	if len(t) > 63 {
		return "", fmt.Errorf("database %s has too long a name to copy for point %s (Postgres allows 63 bytes)", db, point)
	}
	return t, nil
}

// pgConnect connects to the server's maintenance database with the
// store's own user.
func pgConnect(ctx context.Context, raw string) (*pgx.Conn, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	u.Path = "/postgres"
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return pgx.Connect(ctx, u.String())
}

func ident(s string) string { return pgx.Identifier{s}.Sanitize() }

// pgSave copies every user database to a template for point. A database
// can only be copied with nobody connected, so connections are refused
// while it is copied and the open ones are closed.
func pgSave(ctx context.Context, raw, point string) ([]string, int, error) {
	c, err := pgConnect(ctx, raw)
	if err != nil {
		return nil, 0, err
	}
	defer c.Close(context.Background())
	rows, err := c.Query(ctx, `SELECT datname FROM pg_database
		WHERE NOT datistemplate AND datallowconn AND datname <> 'postgres' AND position($1 in datname) = 0
		ORDER BY datname`, templateSuffix)
	if err != nil {
		return nil, 0, err
	}
	dbs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, 0, err
	}
	closed := 0
	for _, db := range dbs {
		tmpl, err := templateName(db, point)
		if err != nil {
			return dbs, closed, err
		}
		if _, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(tmpl)); err != nil {
			return dbs, closed, err
		}
		if _, err := c.Exec(ctx, "ALTER DATABASE "+ident(db)+" ALLOW_CONNECTIONS false"); err != nil {
			return dbs, closed, err
		}
		n, err := terminate(ctx, c, db)
		closed += n
		if err == nil {
			_, err = c.Exec(ctx, "CREATE DATABASE "+ident(tmpl)+" TEMPLATE "+ident(db))
		}
		_, aerr := c.Exec(context.Background(), "ALTER DATABASE "+ident(db)+" ALLOW_CONNECTIONS true")
		if err == nil {
			err = aerr
		}
		if err == nil {
			_, err = c.Exec(ctx, "ALTER DATABASE "+ident(tmpl)+" ALLOW_CONNECTIONS false")
		}
		if err != nil {
			return dbs, closed, fmt.Errorf("saving database %s: %w", db, err)
		}
	}
	return dbs, closed, nil
}

// pgRestore makes each database again from its template.
func pgRestore(ctx context.Context, raw, point string, dbs []string) (int, error) {
	c, err := pgConnect(ctx, raw)
	if err != nil {
		return 0, err
	}
	defer c.Close(context.Background())
	closed := 0
	for _, db := range dbs {
		tmpl, err := templateName(db, point)
		if err != nil {
			return closed, err
		}
		var found bool
		if err := c.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", tmpl).Scan(&found); err != nil {
			return closed, err
		}
		if !found {
			return closed, fmt.Errorf("the copy of database %s for point %s is gone (were the volumes removed?)", db, point)
		}
		if _, err := c.Exec(ctx, "ALTER DATABASE "+ident(db)+" ALLOW_CONNECTIONS false"); err != nil {
			return closed, err
		}
		n, err := terminate(ctx, c, db)
		closed += n
		if err == nil {
			_, err = c.Exec(ctx, "DROP DATABASE "+ident(db)+" WITH (FORCE)")
		}
		if err == nil {
			_, err = c.Exec(ctx, "CREATE DATABASE "+ident(db)+" TEMPLATE "+ident(tmpl))
		}
		if err != nil {
			return closed, fmt.Errorf("restoring database %s: %w", db, err)
		}
	}
	return closed, nil
}

// terminate closes the other connections to db and counts them.
func terminate(ctx context.Context, c *pgx.Conn, db string) (int, error) {
	var n int
	err := c.QueryRow(ctx, `SELECT count(*) FILTER (WHERE pg_terminate_backend(pid))::int
		FROM pg_stat_activity WHERE datname = $1 AND pid <> pg_backend_pid()`, db).Scan(&n)
	return n, err
}
