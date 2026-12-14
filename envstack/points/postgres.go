package points

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// templateSuffix marks a template database a point made. A point name
// starts with a letter, so the work copy's suffix never matches one.
const (
	templateSuffix = "__es_"
	workSuffix     = "__es__work"
)

func templateName(db, point string) (string, error) {
	t := db + templateSuffix + point
	if len(t) > 63 || len(db+workSuffix) > 63 {
		return "", fmt.Errorf("database %s has too long a name to copy for point %s (Postgres allows 63 bytes)", db, point)
	}
	return t, nil
}

// maintenanceDB reports whether the store's own data is in the postgres
// database, which can't be copied while envstack is connected to it.
func maintenanceDB(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	db := strings.Trim(u.Path, "/")
	return db == "" && u.User.Username() == "postgres" || db == "postgres"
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

// cleanup runs statements that must happen even after a failure or an
// interrupt, on a new connection when the old one was closed.
func cleanup(raw string, c *pgx.Conn, stmts ...string) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if c.IsClosed() {
		nc, err := pgConnect(ctx, raw)
		if err != nil {
			return
		}
		defer nc.Close(ctx)
		c = nc
	}
	for _, s := range stmts {
		_, _ = c.Exec(ctx, s)
	}
}

// pgSave copies every user database to a template for point. Each copy is
// made under a work name first, so a failed save leaves an older point of
// the same name whole. A database can only be copied with nobody
// connected, so connections are refused while it is copied and the open
// ones are closed.
func pgSave(ctx context.Context, raw, point string) (dbs []string, closed int, err error) {
	c, err := pgConnect(ctx, raw)
	if err != nil {
		return nil, 0, err
	}
	defer c.Close(context.Background())
	var may bool
	if err := c.QueryRow(ctx, "SELECT rolsuper OR rolcreatedb FROM pg_roles WHERE rolname = current_user").Scan(&may); err != nil {
		return nil, 0, err
	}
	if !may {
		return nil, 0, errors.New("the Postgres user may not create databases, so envstack can't copy them")
	}
	rows, err := c.Query(ctx, `SELECT datname FROM pg_database
		WHERE NOT datistemplate AND datallowconn AND datname <> 'postgres' AND position($1 in datname) = 0
		ORDER BY datname`, templateSuffix)
	if err != nil {
		return nil, 0, err
	}
	if dbs, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return nil, 0, err
	}
	for _, db := range dbs {
		if _, err := templateName(db, point); err != nil {
			return dbs, 0, err
		}
	}
	defer func() {
		if err != nil {
			for _, db := range dbs {
				cleanup(raw, c, "DROP DATABASE IF EXISTS "+ident(db+workSuffix))
			}
		}
	}()
	for _, db := range dbs {
		work := db + workSuffix
		if _, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(work)); err != nil {
			return dbs, closed, err
		}
		if _, err := c.Exec(ctx, "ALTER DATABASE "+ident(db)+" ALLOW_CONNECTIONS false"); err != nil {
			return dbs, closed, err
		}
		n, err := terminate(ctx, c, db)
		closed += n
		if err == nil {
			_, err = c.Exec(ctx, "CREATE DATABASE "+ident(work)+" TEMPLATE "+ident(db))
		}
		cleanup(raw, c, "ALTER DATABASE "+ident(db)+" ALLOW_CONNECTIONS true")
		if err != nil {
			return dbs, closed, fmt.Errorf("saving database %s: %w", db, err)
		}
	}
	// Every copy is made: swap them in for the point's old ones.
	for _, db := range dbs {
		tmpl, _ := templateName(db, point)
		for _, s := range []string{
			"DROP DATABASE IF EXISTS " + ident(tmpl),
			"ALTER DATABASE " + ident(db+workSuffix) + " RENAME TO " + ident(tmpl),
			"ALTER DATABASE " + ident(tmpl) + " ALLOW_CONNECTIONS false",
		} {
			if _, err := c.Exec(ctx, s); err != nil {
				return dbs, closed, fmt.Errorf("saving database %s: %w", db, err)
			}
		}
	}
	return dbs, closed, nil
}

// pgRestore makes each database again from its template: the copy is made
// under a work name first, then swapped in, so a failure leaves the
// database as it was.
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
		work := db + workSuffix
		if _, err := c.Exec(ctx, "DROP DATABASE IF EXISTS "+ident(work)); err != nil {
			return closed, err
		}
		if _, err := c.Exec(ctx, "CREATE DATABASE "+ident(work)+" TEMPLATE "+ident(tmpl)); err != nil {
			cleanup(raw, c, "DROP DATABASE IF EXISTS "+ident(work))
			return closed, fmt.Errorf("restoring database %s: %w", db, err)
		}
		if _, err := c.Exec(ctx, "ALTER DATABASE "+ident(db)+" ALLOW_CONNECTIONS false"); err != nil {
			cleanup(raw, c, "DROP DATABASE IF EXISTS "+ident(work))
			return closed, err
		}
		n, err := terminate(ctx, c, db)
		closed += n
		if err == nil {
			_, err = c.Exec(ctx, "DROP DATABASE "+ident(db)+" WITH (FORCE)")
		}
		if err != nil {
			cleanup(raw, c, "ALTER DATABASE "+ident(db)+" ALLOW_CONNECTIONS true", "DROP DATABASE IF EXISTS "+ident(work))
			return closed, fmt.Errorf("restoring database %s: %w", db, err)
		}
		if _, err := c.Exec(ctx, "ALTER DATABASE "+ident(work)+" RENAME TO "+ident(db)); err != nil {
			// The old database is gone; put the copy in place even if the
			// command was interrupted.
			cleanup(raw, c, "ALTER DATABASE "+ident(work)+" RENAME TO "+ident(db))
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
