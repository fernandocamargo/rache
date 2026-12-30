# rache

rache is a synthetic Brazilian occupational health and eSocial reference consumer of [mechanization-takes-command v0.9.0](https://github.com/everything-dies/mechanization-takes-command). All example identifiers must be fictional. The project is incomplete and is not suitable for real health data or operational use.

The data model separates occupational fitness conclusions from clinical notes and records case evidence in tenant-scoped PostgreSQL tables. The delegated-filing journey describes a handoff without claiming government acceptance.

Filing submission is currently denied: the framework's contextual access hook does not expose the requested grant ID or idempotency key, so it cannot revalidate that specific grant on a replay. The end-to-end revocation scenario and deployment setup still require completion and verification.

Generate and check the service with:

```sh
go generate ./...
go build ./...
go vet ./...
go tool mtc -audit
go tool mtc -lint-migrations -fail-on ERROR
go tool mtc -journey-audit -fail-on ERROR
```
