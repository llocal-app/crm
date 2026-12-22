package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"

	"modernc.org/libc"
	sqlite3 "modernc.org/sqlite/lib"
)

func (e *Engine) DB() *sql.DB { return e.db }

func Pinned(ctx context.Context, db *sql.DB) error {
	var pinned []error
	for i := range db.Stats().OpenConnections {
		conn, err := db.Conn(ctx)
		if err != nil {
			return err
		}
		defer conn.Close()
		conn.Raw(func(dc any) error {
			tls := libc.NewTLS()
			defer tls.Close()
			h := Handle(dc)
			if sqlite3.Xsqlite3_get_autocommit(tls, h) == 0 {
				pinned = append(pinned, fmt.Errorf("connection %d is inside a transaction", i))
			}
			for s := sqlite3.Xsqlite3_next_stmt(tls, h, 0); s != 0; s = sqlite3.Xsqlite3_next_stmt(tls, h, s) {
				if sqlite3.Xsqlite3_stmt_busy(tls, s) != 0 {
					pinned = append(pinned, fmt.Errorf("connection %d has a statement not finished: %s", i, libc.GoString(sqlite3.Xsqlite3_sql(tls, s))))
				}
			}
			return nil
		})
	}
	return errors.Join(pinned...)
}

func Handle(conn any) uintptr {
	v := reflect.ValueOf(conn).Elem()
	if inner := v.FieldByName("sqliteConn"); inner.IsValid() {
		v = inner.Elem().Elem()
	}
	return uintptr(v.FieldByName("db").Uint())
}
