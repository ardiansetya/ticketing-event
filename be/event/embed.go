package event

import "embed"

//go:embed db/migrations/*.sql
var Migrations embed.FS
