package main

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"

	"tools.xdoubleu.com/platform/api/gate"
)

// movedApp has a program, an address and a database of its own (cmd/<app>). Here
// are only its tools for programs such as Claude, until those move as well.
type movedApp struct {
	App
	MCPToolProvider
}

// Routes adds nothing: spa.Config.Moved leads visitors to the new address.
func (movedApp) Routes(string, *gate.Router) {}

// ApplyMigrations does nothing: the app takes care of its own database.
func (movedApp) ApplyMigrations(context.Context, *pgxpool.Pool) error { return nil }
