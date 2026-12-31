# rache

rache is a synthetic Brazilian occupational health and eSocial reference consumer of [mechanization-takes-command v0.14.0](https://github.com/everything-dies/mechanization-takes-command). All example identifiers must be fictional. The project is incomplete and is not suitable for real health data or operational use.

The core has no cloud or broker SDK dependencies for this PostgreSQL and HTTP consumer. Journey-aware anatomy and the MCP blast radius include journey bindings and steps.

`lib/calendar` provides deterministic business-day calculations with a Brazilian national holiday preset and local dates; `lib/cases` provides pure delegated-filing transitions and handoff acknowledgement digests.

The data model separates occupational fitness conclusions from clinical notes and records case evidence in tenant-scoped PostgreSQL tables. The delegated-filing journey describes a handoff without claiming government acceptance.

Authority revocation requires fresh MFA (within 15 minutes) and rejects delegated callers. Clinical records also reject delegated access. Integration tests exercise [mtc-auth v0.1.1](https://github.com/everything-dies/mtc-auth) for browser step-up and [mtc-approvals v0.1.1](https://github.com/everything-dies/mtc-approvals) for tenant-scoped approval chains. The framework's `platform/repro` sanitizes and replays captured requests for debugging.

Generate and check the service with:

```sh
go generate ./...
go build ./...
go vet ./...
go tool mtc -audit
go tool mtc -lint-migrations -fail-on ERROR
go tool mtc -journey-audit -fail-on ERROR
```
