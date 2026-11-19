//go:build android || sqlite_cgo

package app

import (
	"database/sql"
	"github.com/mattn/go-sqlite3"
)

// Android's seccomp policy rejects legacy syscalls used by the translated libc
// on x86_64. Use the bundled SQLite amalgamation through the Android NDK instead.
// The optional sqlite_cgo tag runs the shared backend tests against this driver.
func init() { sql.Register("sqlite", &sqlite3.SQLiteDriver{}) }
