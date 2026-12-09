---
id: 203
title: "A statement's outcome is reported when its rows finish, not when QueryContext returns"
area: observability
status: active
tags: [interceptor, outcome, rows, error, metrics, tracing, logging, RETURNING, OUTPUT]
issues: [423]
related: [46, 141]
changed_by: []
code: [internal/exec/exec.go, internal/exec/observe.go, internal/scan/scan.go, run.go, query.go, raw.go, tx.go, schema.go]
tests: [tests/features/developer_tooling/late_rows_error_test.go]
---

# 203. A statement's outcome is reported when its rows finish, not when QueryContext returns

**In short:** `Observed.QueryContext` used to call the interceptor `After` as soon as the driver returned a `*sql.Rows`, before the rows were read. A driver that reports an error while the rows are read therefore reached the caller but not the interceptors: MariaDB's `RETURNING` and SQL Server's `OUTPUT` report a duplicate-key failure while the read-back rows are fetched, and PostgreSQL can raise an error on a later row. Metrics counted the statement as successful, the logger wrote the debug "ant: statement" line instead of the error line, and the OpenTelemetry span ended OK (#423). The outcome is now finalized when the wrapped rows close, carrying the terminal `rows.Err()` or a scan error; the reported duration still ends when the database answers, as the metrics docs state.

## Decision

`internal/exec` gains a small `Rows` interface (`Next`, `Scan`, `Close`, `Err`, `Columns`) that `*sql.Rows` satisfies. `Executor.QueryContext` returns `Rows` instead of the concrete `*sql.Rows`, so the observing executor can return an `observedRows` wrapper. The wrapper records an error from `Next` (the terminal `Rows.Err()`) and from `Scan`, and its `Close` finalizes the single `After` once (guarded by `sync.Once`) with that error, falling back to `Rows.Err()` and then the close error. The duration is pinned at the moment `QueryContext` returns the rows (`answered`) and reused for the delayed outcome, so fetch time is not added to the statement duration.

The wrapper is transparent to reading: it embeds the inner `Rows` and only overrides `Next`, `Scan` and `Close`. Nested observing executors (a session executor over a transaction executor) compose: each layer wraps and finalizes its own `After`, and the error is captured at every layer.

The root query layer and `internal/scan` accept the `Rows` interface rather than `*sql.Rows`; the concrete database/sql handles are adapted at the few boundaries that pass one as an `exec.Executor` (`exec.DB`, `exec.Tx`, `exec.Conn`). The public `schema.Querier` seam is intentionally left returning `*sql.Rows`, so migration and dialect introspection are unchanged and do not take the new internal interface. `EnsureCreated`'s two introspection reads run on the primary pool instead of the observing executor: they are bootstrap metadata reads, not application statements, and the pool already satisfies `schema.Querier`.

## Why not defer inside the existing `*sql.Rows`

`*sql.Rows` is a concrete struct and cannot be wrapped while the method still returns `*sql.Rows`, so observing close requires an interface return. The change is confined to the internal `exec` package and the unexported query helpers; `schema.Querier` and every migration/dialect signature stay concrete.

## Tests

`tests/features/developer_tooling/late_rows_error_test.go` pins the contract on every configured database via `testdb.ForOnly`:

- `TestInterceptorReportsErrorsArrivingDuringRows` — a `SELECT 'not-an-int'` scanned into an int fails while reading on all dialects, and a PostgreSQL `generate_series` division-by-zero fails on a later row; both must leave an `Outcome` with a non-nil error.
- `TestInterceptorReportsLateWriteError` — a duplicate email insert must report the error to `After` on MariaDB (RETURNING) and SQL Server (OUTPUT); it also guards PostgreSQL/MySQL/SQLite where the error is returned directly.

The pre-existing interceptor, session-interceptor, logging, Each/stream and InsertMany read-back suites stay green, as do the in-tree `metrics` and `contrib/otel` tests that consume `Outcome`.
