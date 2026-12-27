package migrations

import "embed"

// FS embeds all SQL migration files so the single Go binary can boot cleanly anywhere.
//
//go:embed *.sql
var FS embed.FS
