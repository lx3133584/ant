---
id: 183
title: "A new unique NOT NULL column is added NULL and filled before NOT NULL"
area: migrations
status: active
tags: [unique, not-null, backfill, zero-value, SET NOT NULL, add-column]
issues: [304]
related: [52, 131]
changed_by: []
code: [schema/change.go, schema/script.go, dialect/postgres/ddl.go, dialect/mysql/ddl.go, dialect/sqlserver/ddl.go, dialect/sqlite/ddl.go]
tests: [tests/features/migrations/unique_not_null_test.go, schema/script_304_test.go]
---
# 183. A new unique NOT NULL column is added NULL and filled before NOT NULL

**In short:** A new single-column `UNIQUE` `NOT NULL` column on a table with rows no longer gets the dialect zero value as a blanket `DEFAULT`: every existing row would receive the same zero (the empty string for text), and the unique constraint then fails with SQLSTATE 23505 on the duplicate the default itself wrote (#304). It follows the shape decision 131 gave a required foreign-key column: the column is added nullable, the generated file warns that the caller must fill distinct values between the two statements, and only then is `SET NOT NULL` emitted; the unique constraint is a later change and is added after that.

## Decision

`schema.Backfill` detects a newly added `NOT NULL` column that is the sole column of a unique constraint or unique index the same plan adds (`uniqueSingleColumn`). Instead of assigning `AddColumn.Backfill` the dialect zero value, it sets `AddColumn.DeferNotNull`; each DDL renderer then gives the column the same nullable-then-NOT-NULL shape it already gives `AddColumn.References`:

- PostgreSQL emits `ADD COLUMN` with the column forced nullable followed by `ALTER COLUMN ... SET NOT NULL`.
- MySQL and MariaDB emit `ADD COLUMN` nullable followed by `MODIFY COLUMN ... NOT NULL`.
- SQL Server emits `ADD` nullable followed by `ALTER COLUMN ... NOT NULL`.
- SQLite cannot alter a column to `NOT NULL`, so its rebuild emits the nullable `ADD COLUMN` in place first; the caller's fill `UPDATE` runs at that point; the rebuild then copies the filled column into the final table whose `CREATE TABLE` has the `NOT NULL` column and unique constraint (the `RebuildTable.From` is adjusted to include the added nullable column, so `Copied` selects it).

`AddColumn.Warning` explains that the fill values must be distinct and shows the `UPDATE ... SET <col> = ...` step. Plan ordering already places `addColumns` before `addRest` (which carries `AddUnique` and unique `CreateIndex`), so the constraint is created after the NOT NULL step.

The generated file is plain SQL the caller edits, as in decision 131: with no fill, `up` fails on a non-empty table at the NOT NULL enforcement, which names the problem (PostgreSQL "contains null values"; MySQL "Invalid use of NULL value"; MariaDB 11.8 reports the same strict-mode rejection as error 1265 "data truncated"; SQL Server rejects the NULLs; SQLite fails the rebuild copy with "NOT NULL constraint failed"). The test fills the column from an already-unique column and then reaches `No drift`. Refusing at diff time when no fill expression is supplied was considered (the claim on #304 leaned that way) but not taken: the generator does not know the table's rows or a suitable distinct expression, and the deferred skeleton plus the explicit warning matches the established foreign-key story. A placeholder `UPDATE` that quietly fails on `up` is the bug this issue reports; the skeleton instead fails loudly at NOT NULL enforcement.

A composite unique key whose new column is one of several keeps the zero-fill path: the other key columns can still distinguish rows, and the single-column case is the one where the zero default is guaranteed to duplicate. Nullable unique columns are unchanged (PostgreSQL and SQLite allow multiple NULLs).

## Tests

`tests/features/migrations/unique_not_null_test.go` reproduces #304 with two existing rows on every dialect (`each`): `TestNewUniqueNotNullColumnOnRows` asserts the dialect-specific nullable `ADD` precedes NOT NULL enforcement and the unique constraint, with no blanket `DEFAULT ''`; inserts the fill `UPDATE unique_nicks SET nick = name` at the ADD fill point; applies the file; reaches `No drift`; and stores the distinct fills `alice`, `bob`. `TestNewUniqueNotNullColumnUnfilledFails` applies the skeleton unfilled and asserts the dialect's loud NOT NULL rejection (it does not re-run the same project, since MySQL/MariaDB/SQL Server commit DDL outside a transaction and leave the earlier statements applied). The PostgreSQL-only `TestNewUniqueUUIDNotNullColumnOnRows` pins the per-row `gen_random_uuid()` generator path; `TestConstantZeroFill` and `TestUniqueSingleColumnDetection` in `schema/script_304_test.go` pin the classifier. The decision-131 foreign-key test (`TestNewRequiredForeignKeyColumn`) stays green.

## Review boundaries (PR #369, 2026-12-09)

Two cases the first implementation over-matched, both raised in review and covered by tests:

- **Per-row generators are not constant zero fills.** `Dialect.Zero("uuid")` is `gen_random_uuid()`, a function call that gives every existing row its own distinct value, so a unique `uuid` NOT NULL column added to a populated table already works on main via the normal backfill path. The deferral now requires `constantZeroFill(backfill)` — the fill expression is a literal shared by every row (the scalar zeros `''`, `0`, `false`, `'null'`, `'{}'`, bit strings, …); function-call expressions (`gen_random_uuid()`, `now()`) keep the ordinary `ADD COLUMN ... DEFAULT <expr>` + `DROP DEFAULT` path. `TestNewUniqueUUIDNotNullColumnOnRows` (PostgreSQL) pins the generated `... uuid NOT NULL DEFAULT gen_random_uuid()` shape and two distinct stored UUIDs; `TestConstantZeroFill` pins the classifier.
- **Partial unique indexes are excluded.** A `CreateIndex` with `Index.Where != ""` constrains only rows matching the predicate; rows outside it cannot collide on the shared zero, so `uniqueSingleColumn` does not qualify it and it keeps the zero-fill path (`partial_unique_index_keeps_zero_fill`).

The feature test also asserts the deferred-fill warning on its own `-- WARNING:` comment line (matching the exact `UPDATE <table> SET <col> = ...` text) instead of loose `Contains("UPDATE")`/`Contains("unique")` substrings that also match the SQL statements.

- **Cross-dialect rendering after the migration-engine refactor (merge with main, 2026-12-09).** Main's decision 194–202 split migration support into per-dialect parts and the CI `rest` shards now run `tests/features/migrations` on every database, so the PostgreSQL-only renderer left the deferred flag unconsumed on MySQL/MariaDB/SQL Server/SQLite (they emitted a direct `NOT NULL` add and the new test failed). The deferred shape is now rendered by all four non-PostgreSQL DDL builders as above, and the feature test runs the full fill/apply/drift/row assertion on SQLite, MySQL, MariaDB and PostgreSQL locally and SQL Server in CI. The uuid generator test stays PostgreSQL-only because `gen_random_uuid()` is the PostgreSQL zero; the shared classifier still covers the constant-vs-generator split.
