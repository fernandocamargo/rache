package main

import (
	"github.com/fernandocamargo/rache/store/migrations"
	"github.com/everything-dies/mechanization-takes-command/platform/host"
)

func main() {
	host.MigrateMain(migrations.Files)
}
