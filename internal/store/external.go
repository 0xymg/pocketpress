package store

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

const (
	SQLite     = "sqlite"
	PostgreSQL = "postgresql"
	MySQL      = "mysql"
)

// OpenDatabase opens an operator-configured connection. Connection errors are
// deliberately generic because drivers may include connection parameters.
func OpenDatabase(ctx context.Context, dataDir, engine, address string) (*Store, error) {
	if engine == SQLite || engine == "" {
		return Open(dataDir)
	}
	connector, err := externalConnector(engine, address)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(dialectConnector{Connector: connector, engine: engine})
	// Existing transactional services assume writes on one instance are serialized.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("could not connect to %s", engine)
	}
	return &Store{db: db}, nil
}

func externalConnector(engine, address string) (driver.Connector, error) {
	switch engine {
	case PostgreSQL:
		u, err := url.Parse(address)
		if err != nil || (u.Scheme != "postgresql" && u.Scheme != "postgres") || u.Hostname() == "" || u.Path == "" || u.Path == "/" {
			return nil, fmt.Errorf("invalid PostgreSQL connection URL")
		}
		cfg, err := pgx.ParseConfig(address)
		if err != nil {
			return nil, fmt.Errorf("invalid PostgreSQL connection URL")
		}
		cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
		return stdlib.GetConnector(*cfg), nil
	case MySQL:
		cfg, err := mysql.ParseDSN(address)
		if err != nil || cfg.DBName == "" {
			return nil, fmt.Errorf("invalid MySQL connection string")
		}
		cfg.MultiStatements = true // Required for the embedded schema scripts.
		cfg.ClientFoundRows = true // Preserve UPDATE matching semantics.
		cfg.AllowAllFiles = false
		cfg.Collation = "utf8mb4_0900_bin"
		connector, err := mysql.NewConnector(cfg)
		if err != nil {
			return nil, fmt.Errorf("invalid MySQL connection string")
		}
		return connector, nil
	default:
		return nil, fmt.Errorf("unknown database driver")
	}
}

func Dialect(db *sql.DB) string {
	if d, ok := db.Driver().(dialectDriver); ok {
		return d.engine
	}
	return SQLite
}

type dialectConnector struct {
	driver.Connector
	engine string
}

func (c dialectConnector) Driver() driver.Driver {
	return dialectDriver{Driver: c.Connector.Driver(), engine: c.engine}
}

func (c dialectConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.Connector.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return dialectConn{Conn: conn, engine: c.engine}, nil
}

type dialectDriver struct {
	driver.Driver
	engine string
}

type dialectConn struct {
	driver.Conn
	engine string
}

func (c dialectConn) Prepare(query string) (driver.Stmt, error) {
	return c.Conn.Prepare(adaptQuery(c.engine, query))
}

func (c dialectConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	return c.Conn.(driver.ConnPrepareContext).PrepareContext(ctx, adaptQuery(c.engine, query))
}

func (c dialectConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, adaptQuery(c.engine, query), args)
}

func (c dialectConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, adaptQuery(c.engine, query), args)
}

func (c dialectConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	return c.Conn.(driver.ConnBeginTx).BeginTx(ctx, opts)
}

func (c dialectConn) Ping(ctx context.Context) error {
	return c.Conn.(driver.Pinger).Ping(ctx)
}

func (c dialectConn) ResetSession(ctx context.Context) error {
	return c.Conn.(driver.SessionResetter).ResetSession(ctx)
}

func (c dialectConn) IsValid() bool {
	if validator, ok := c.Conn.(driver.Validator); ok {
		return validator.IsValid()
	}
	return true
}

// dbBindings uses PostgreSQL's positional parameters while leaving question
// marks inside quoted SQL literals and identifiers untouched.
func dbBindings(query string) string {
	var out strings.Builder
	var quote byte
	n := 0
	for i := 0; i < len(query); i++ {
		ch := query[i]
		switch {
		case quote != 0:
			out.WriteByte(ch)
			if ch == quote {
				quote = 0
			}
		case ch == '\'' || ch == '"':
			quote = ch
			out.WriteByte(ch)
		case ch == '?':
			n++
			fmt.Fprintf(&out, "$%d", n)
		default:
			out.WriteByte(ch)
		}
	}
	return out.String()
}
