# rache

rache is a synthetic Brazilian occupational health and eSocial reference consumer of [mechanization-takes-command v0.17.2](https://github.com/everything-dies/mechanization-takes-command). All example identifiers must be fictional. The project is incomplete and is not suitable for real health data or operational use.

The core has no cloud or broker SDK dependencies for this PostgreSQL and HTTP consumer. Journey-aware anatomy and the MCP blast radius include journey bindings and steps.

`lib/calendar` provides deterministic business-day calculations with a Brazilian national holiday preset and local dates; `lib/cases` provides pure delegated-filing transitions and handoff acknowledgement digests.

`lib/rules` resolves effective-dated rules, including a limited 2026 Brazilian SST snapshot based on [NR-7](https://www.gov.br/trabalho-e-emprego/pt-br/assuntos/inspecao-do-trabalho/seguranca-e-saude-no-trabalho/sst-portarias/2020/portaria_seprt_6-734_-altera_a_nr_07.pdf) and the [eSocial S-2220 manual](https://www.gov.br/esocial/pt-br/documentacao-tecnica/manuais/mos-s-1-3-consolidada-ate-a-no-s-1-3-07-2026-com-marcacoes.pdf); it does not replace professional review. `lib/ledger` offers an in-memory balanced journal with reversal entries. `lib/custody` links content-addressed artifacts and custody transfers; verification requires a trusted copy of the chain or its final hash to detect replacement or truncation.

`escalate-filing` records a tenant-scoped review request for a filing. Physicians and authority administrators can request review; agents and delegated callers cannot.

`reconcile-intent` looks up a tenant-scoped dispatch attempt using its run ID and returns the adapter’s observed outcome. A non-receipt observation alone does not establish that an in-flight dispatch can no longer transmit; it must not be used by itself to justify another transmission. The `delegated-filing@2.0.0` journey describes correction and reconciliation paths as well as acceptance, handoff, and review exits. It is a model: the service does not yet enforce dispatch quiescence, assign corrections, or execute the entire loop.

The data model separates occupational fitness conclusions from clinical notes and records case evidence in tenant-scoped PostgreSQL tables. The delegated-filing journey describes a handoff without claiming government acceptance.

Authority revocation requires fresh MFA (within 15 minutes) and rejects delegated callers. Clinical records also reject delegated access. The service uses [mtc-guard v0.1.1](https://github.com/everything-dies/mtc-guard) for adaptive AIMD load shedding based on database pool saturation and `/metrics` integration. Integration tests exercise [mtc-auth v0.1.3](https://github.com/everything-dies/mtc-auth) for browser step-up and [mtc-approvals v0.1.2](https://github.com/everything-dies/mtc-approvals) for tenant-scoped approval chains. The framework's `platform/repro` sanitizes and replays captured requests for debugging. `TestRacheBugObfuscationAndPG17Rehydration` proves that one sanitized bundle preserves foreign keys when rehydrated into PostgreSQL 17 and supplies the same pseudonymized path to a database-free frontend replay, without customer impersonation. Set `STORETEST_DATABASE_URL` to run the live database portion.

Generate and check the service with:

```sh
go generate ./...
go build ./...
go vet ./...
go tool mtc check --fail-on ERROR
```
