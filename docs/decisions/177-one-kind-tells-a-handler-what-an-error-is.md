---
id: 177
title: "One kind tells a handler what an error is"
area: errors
status: active
tags: [KindOf, ErrorKind, KindNotFound, KindInvalid, KindConflict, KindRetry, KindUnavailable, KindCanceled, handler, http, status]
issues: [343]
related: [45, 69]
changed_by: []
code: [errors_kind.go]
tests: [errors_kind_test.go, tests/features/developer_tooling/errors_test.go]
---

# 177. One kind tells a handler what an error is

**In short:** `ant.KindOf` answers `ant.ErrorKind` for an error, from its SQLSTATE or its sentinel, so an HTTP handler picks a status without knowing which of ant's 41 sentinels it got.

## Decision

A handler that answers `500` for every error turns a bad cursor into a server bug, while a handler that answers `400` for every ant error blames the client for a broken connection. Neither is a reader of `IsUniqueViolation` and its siblings, since there is no one place that says how the 41 sentinels in `errors.go` differ. `KindOf` is that place: it reads the SQLSTATE where there is one, then the sentinels a request can cause, and leaves everything else `KindInternal`.

The order is: a canceled context first, since a client that left gets nothing; a SQLSTATE code next, since the driver's word beats any sentinel wrapped around it; then `ErrNotFound`, `ErrConcurrency`, `ErrCursor` and `ErrPaging`, and any `ValidationError`. Kinds are seven-wide on purpose, small enough to map in a switch: `KindInternal`, `KindNotFound`, `KindInvalid`, `KindConflict`, `KindRetry`, `KindUnavailable`, `KindCanceled`.

A foreign key failure (`23503`) depends on the statement: a write names a row that is not there (`KindInvalid`), a delete removes a row still referred to (`KindConflict`). Without the statement it cannot be told which, so it is `KindConflict`. `FailedSQL` carries the statement, as decision 69 already made safe for a log.

A lock timeout (`55P03`) is `KindRetry` with the deadlocks, not `KindUnavailable`: the row was free until someone else took it, and a second try usually finds it free again. A full set of connections (`53300`) is `KindUnavailable`.

Everything not listed stays `KindInternal`, so a new sentinel is a loud `500` until it is placed, rather than a quiet `400` that hides a bug. `nil` is `KindInternal` too, as with `IsUniqueViolation`.

Rejected: a status code on each error, which pins the kind to HTTP and leaves gRPC without one; a `KindOf` that returns the sentinel's message, which is the error already; classifying by string, which decision 45 already ruled out.
