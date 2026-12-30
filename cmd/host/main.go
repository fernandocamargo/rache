package main

import (
	"github.com/fernandocamargo/rache/app"
	"github.com/fernandocamargo/rache/service"
	"github.com/fernandocamargo/rache/store/migrations"
	"github.com/everything-dies/mechanization-takes-command/platform/host"
	"github.com/everything-dies/mechanization-takes-command/platform/postgres"
)

func main() {
	host.Main(service.NewServiceWithServices, service.OutboxPolicies, app.ConfiguredServices, postgres.WithMigrations(migrations.Files))
}
