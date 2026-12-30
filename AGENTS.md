# Mechanization Takes Command (mtc) — Agent Guidance

## The 3-File Feature Contract

Each feature lives in its own directory under `features/<name>/`. The contract consists of three files:

| File | Author | Purpose |
|---|---|---|
| `feature.json` | Team / Spec | Declares the feature's contract: kind, route or topic, roles, invariants, and work mode. |
| `contracts.go` | **You** | Pure Go business decisions: type declarations and decision functions. One decision per function. |
| `zz_generated.go` | `go tool mtc` | Typed wiring, tenant isolation, parameter binding, transactions, and HTTP/queue dispatch. **Never edit this file.** |

## Progressive-Disclosure Routing into REFERENCE.md

Read Part 1 before writing any feature. Then read only the part matching the `kind` in your `feature.json`:

| Your `feature.json` has | Read in `REFERENCE.md` |
|---|---|
| no `kind`, or `"kind": "http"` | Part 1, then Part 2 (HTTP endpoints) |
| `"kind": "saga"` | Part 1, then Part 3 (Sagas with compensation) |
| `"kind": "consumer"` | Part 1, then Part 4 (Message consumers with deduplication) |
| `"kind": "projection"` | Part 1, then Part 5 (Ordered event read models) |
| a need that no contract covers | Part 1, then Part 6 (Custom contracts) |
| `"kind": "schedule"` | Part 1, then Part 7 (Schedules, sweeps, and polling) |

## Compile-Time AST Wall

The `mtc` generator enforces strict AST guardrails at build time. Violations reject generation before compilation:

- **Forbidden Imports:** Never import `database/sql`, `github.com/jackc/pgx`, `net/http`, or third-party HTTP/database clients in feature code.
- **Clock:** Never call `time.Now()` or `time.Sleep()`. Use `env.Clock.Now()` or `services.Clock`.
- **Transactions:** Never open raw transactions or call `platform.Scoped`. Every transaction provided via `env.Tx` is already scoped to the caller's tenant.
- **Locking:** Never call `tx.Lock`. Declare `"work": "claim"` in `feature.json` to coordinate concurrent work.
- **Outbox Publishing:** Never call `Queue.Publish` directly. Use `env.Publish(topic, body)` to commit events atomically with business state.
- **Relational Tables:** Import `store/tables` and use typed table handles (`tables.<Name>.Find`, `tables.<Name>.Get`, `tables.<Name>.Put`, `tables.<Name>.Replace`).
- **External Services:** Remote clients live in `app.Services` (available to `Prepare`, `Ask`, `Optional`, and saga steps). Transactional contracts receive `factory.Env` without external service handles to keep transactions fast and infallible.

## The Repair and Verification Loop (Way B+)

1. **Read `feature.json`**: Understand the route/topic, work mode, and roles.
2. **Run `go generate ./...`**: If `contracts.go` is missing, the generator writes a complete stub containing every required type and function with decision comments. If signatures mismatch, it reports exact signatures.
3. **Author decisions in `contracts.go`**: Implement the decision functions and declare request/response types (`Input`, `Output`, `State`, etc.).
4. **Build & Test**:
   ```sh
   go generate ./... && go build ./... && go test -race ./features/<name>/
   ```
5. **Audit & Lint**:
   ```sh
   go tool mtc -audit
   go tool mtc -lint-migrations -fail-on ERROR
   ```

## Built-in MCP Oracle (`go tool mtc -mcp`)

Inspect the architecture and blast radius directly via the MCP server configured in `.mcp.json`:

- `mtc_blast_radius`: Impact graph for a table or feature across 1 or 2 dependency hops.
- `mtc_forensics`: Static contention hotspots, deadlock cycles, cyclic foreign keys, and SSI hazards.
- `mtc_audit`: Static security, tenancy, isolation, and guardrail inventory.
- `mtc_lint_migrations`: Zero-downtime PostgreSQL 17 lock and rewrite safety linter.
- `mtc_slots`: Contract vocabulary manifest for features.
- `mtc_anatomy_diff`: Compare base and head anatomy snapshots against severity gates.
