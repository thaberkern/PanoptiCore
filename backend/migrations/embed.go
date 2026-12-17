package migrations

import "embed"

// FS holds all versioned SQL migration files.
//
//go:embed *.sql
var FS embed.FS
