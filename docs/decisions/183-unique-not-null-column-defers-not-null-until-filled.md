---
id: 183
title: "A new unique NOT NULL column is added NULL and filled before NOT NULL"
area: migrations
status: active
tags: [unique, not-null, backfill, zero-value, SET NOT NULL, add-column]
issues: [304]
related: [52, 131]
changed_by: []
code: [schema/change.go, schema/script.go, dialect/postgres/ddl.go]
tests: [tests/features/migrations/unique_not_null_test.go, schema/script_304_test.go]
---
# 183. A new unique NOT NULL column is added NULL and filled before NOT NULL

**In short:** A new single-column `UNIQUE` `NOT NULL` column on a table with rows no longer gets the dialect zero value as a blanket `DEFAULT`: every existing row would receive the same zero (the empty string for text), and the unique constraint then fails with SQLSTATE 23505 on the duplicate the default itself wrote (#304). It follows the shape decision 131 gave a required foreign-key column: the column is added nullable, the generated file warns that the caller must fill distinct values between the two statements, and only then is `SET NOT NULL` emitted; the unique constraint is a later change and is added after that.

## Decision

`schema.Backfill` now detects a newly added `NOT NULL` column that is the sole column of a unique constraint or unique index the same plan adds (`uniqueSingleColumn`). Instead of assigning `AddColumn.Backfill` the dialect zero value, it sets `AddColumn.DeferNotNull`; the PostgreSQL DDL renderer then emits `ADD COLUMN` with the column forced nullable followed by `ALTER COLUMN ... SET NOT NULL`, exactly as it already does for `AddColumn.References`. `AddColumn.Warning` explains that the fill values must be distinct and shows the `UPDATE ... SET <col> = ...` step. Plan ordering already places `addColumns` before `addRest` (which carries `AddUnique` and unique `CreateIndex`), so the constraint is created after the NOT NULL step.

The generated file is plain SQL the caller edits, as in decision 131: with no fill, `up` fails on a non-empty table with "contains null values", which names the problem; the test fills the column from an already-unique column and then reaches `No drift`. Refusing at diff time when no fill expression is supplied was considered (the claim on #304 leaned that way) but not taken: the generator does not know the table's rows or a suitable distinct expression, and the deferred skeleton plus the explicit warning matches the established foreign-key story. A placeholder `UPDATE` that quietly fails on `up` is the bug this issue reports; the skeleton instead fails loudly at `SET NOT NULL`.

A composite unique key whose new column is one of several keeps the zero-fill path: the other key columns can still distinguish rows, and the single-column case is the one where the zero default is guaranteed to duplicate. Nullable unique columns are unchanged (PostgreSQL and SQLite allow multiple NULLs).

## Tests

`tests/features/migrations/unique_not_null_test.go` (`TestNewUniqueNotNullColumnOnRows`, PostgreSQL via `fixture.Each`) reproduces #304 with two existing rows: the generated file must contain the nullable `ADD COLUMN "nick" text;` and `SET NOT NULL` in that order before `UNIQUE ("nick")`, with no `DEFAULT ''`; applying the unfilled skeleton fails with "contains null values"; rewriting the file to `UPDATE unique_nicks SET nick = name` before `SET NOT NULL` applies cleanly, reports `No drift`, and stores the distinct fills `alice`, `bob`. The decision-131 foreign-key test (`TestNewRequiredForeignKeyColumn`) stays green.

## Review boundaries (PR #369, 2026-12-09)

Two cases the first implementation over-matched, both raised in review and covered by tests:

- **Per-row generators are not constant zero fills.** `Dialect.Zero("uuid")` is `gen_random_uuid()`, a function call that gives every existing row its own distinct value, so a unique `uuid` NOT NULL column added to a populated table already works on main via the normal backfill path. The deferral now requires `constantZeroFill(backfill)` — the fill expression is a literal shared by every row (the scalar zeros `''`, `0`, `false`, `'null'`, `'{}'`, bit strings, …); function-call expressions (`gen_random_uuid()`, `now()`) keep the ordinary `ADD COLUMN ... DEFAULT <expr>` + `DROP DEFAULT` path. `TestNewUniqueUUIDNotNullColumnOnRows` (PostgreSQL) pins the generated `... uuid NOT NULL DEFAULT gen_random_uuid()` shape and two distinct stored UUIDs; `TestConstantZeroFill` pins the classifier.
- **Partial unique indexes are excluded.** A `CreateIndex` with `Index.Where != ""` constrains only rows matching the predicate; rows outside it cannot collide on the shared zero, so `uniqueSingleColumn` does not qualify it and it keeps the zero-fill path (`partial_unique_index_keeps_zero_fill`).

The feature test also asserts the deferred-fill warning on its own `-- WARNING:` comment line (matching the exact `UPDATE <table> SET <col> = ...` text) instead of loose `Contains("UPDATE")`/`Contains("unique")` substrings that also match the SQL statements.
