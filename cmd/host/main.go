package main

import (
	"github.com/everything-dies/mechanization-takes-command/platform"
	"github.com/everything-dies/mechanization-takes-command/platform/host"
	"github.com/everything-dies/mechanization-takes-command/platform/postgres"
	"github.com/fernandocamargo/rache/adapters/esocial"
	"github.com/fernandocamargo/rache/app"
	"github.com/fernandocamargo/rache/service"
	"github.com/fernandocamargo/rache/store/migrations"
)

func main() {
	host.Main(service.NewServiceWithServices, service.OutboxPolicies, func(deps platform.Dependencies) (app.Services, error) {
		services, err := app.ConfiguredServices(deps)
		if err != nil {
			return services, err
		}
		services.Esocial = app.NewEsocial(&esocial.SyntheticClient{})
		return services, nil
	}, postgres.WithMigrations(migrations.Files))
}
