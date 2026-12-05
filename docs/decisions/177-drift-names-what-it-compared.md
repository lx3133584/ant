---
id: 177
title: "Drift names what it compared, not always migrations"
area: migrations
status: active
tags: [drift, ErrDrift, adopt, error, models, snapshot]
issues: [355]
related: [57, 59, 73]
changed_by: []
code: [migrate/config.go, migrate/operate.go]
tests: [tests/features/migrations/drift_test.go, tests/features/migrations/source_test.go]
---

# 177. Drift names what it compared, not always migrations

**In short:** `ErrDrift` says only that the database differs, and the wrap names what it was compared with — `the models` or `the snapshot` — so adopting a database no longer ends in "differs from the migrations" when no migration exists yet.

## Decision

`drift` compares the database with the snapshot, or with the models when no migration exists yet, which is how adopting a database starts (#59). Its output named the right side, but the returned error always read "ant: database differs from the migrations", contradicting the line above it on an adopting run (#355).

The sentinel now carries only the fact, `ant: database differs`, and `drift` wraps it with the source it was given: `ant: database differs from the models: 3 differences`, or `from the snapshot` when migrations exist. `errors.Is(err, migrate.ErrDrift)` is unchanged, and no caller reads the old text. The count and its singular form are unchanged.

Rejected:

- Two sentinels, one per source, would make `errors.Is` callers choose a side when most only want to know there is drift.
- Keeping "migrations" in the sentinel would keep the adopting output self-contradictory.
