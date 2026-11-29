---
id: 177
title: "A ValidationError names the JSON field, and Check validates before the write"
area: models
status: active
tags: [ValidationError, Field, json, Query.Check, Check, b.Validate, client, 422]
issues: [340]
related: [143, 157]
changed_by: []
code: [errors.go, hooks.go, query.go, internal/meta/meta.go]
tests: [tests/features/lifecycle/check_test.go, tests/features/lifecycle/validate_test.go]
---

# 177. A ValidationError names the JSON field, and Check validates before the write

**In short:** `ValidationError.Field` is the field's JSON name, as a client sends it, and `q.Check(ctx)` runs the field rules over matching rows before a write runs them over one.

## Decision

A client knows the JSON key it sent, `email`, never the Go field, `Email`. The handler that answered with `invalid.Field` had to map one to the other with reflection over the model's tags, in every app. `Field` is now the field's json tag name, and the Go name where there is no tag or it is `-`. The column name was a second candidate and is wrong more often: it is ant's naming, which a client does not see. `meta.Field` keeps it, as `JSON`, so nothing has to hold the struct type to find the tag.

The JSON name is the one `encoding/json` will write, so an anonymous struct field tagged with a json name nests its children under it: `base.id`, not `id`.

Rules ran only inside a write, so a form could not be answered before anything was written. `Check` reads the matching rows and runs their rules, returning the `ValidationError` of each failing row, joined. It writes nothing; the fix is the caller's next write. Rows stream through `Each`, so a check over three rows changes the three entities it read. The check covers only the rows the query reads, and a query that is narrowed, `Where` and `Limit`, is a check of that part rather than of the table; no limit reads every row. A query that fails partway returns the failures found so far joined with the read error, so a caller can log both.

Rejected: naming the column, since it is not what the client sent; a separate `Check` package that repeats the read path; running the rules inside `All`, which the callers already have.
