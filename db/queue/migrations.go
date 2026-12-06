package queueschema

import (
	"embed"
	"io/fs"
)

//go:embed migrations/*.sql
var files embed.FS

// Migrations returns the embedded SQL directory as the root Goose scans.
func Migrations() (fs.FS, error) {
	return fs.Sub(files, "migrations")
}
