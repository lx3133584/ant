---
id: 274
title: "A hook with another signature is refused"
area: hooks
status: active
tags: [hooks, BeforeInsert, AfterLoad, Validate, signature, Open, GORM, Bun]
issues: [648]
related: [214]
changed_by: []
code: [lifecycle_hooks.go, model_config.go]
tests: [tests/features/model_definition/hook_signature_test.go]
---

# 274. A hook with another signature is refused

**In short:** `Open` fails for a model whose `BeforeInsert`, `AfterLoad` or other hook has a signature ant doesn't call, unless it is another library's hook. A `Validate` is left alone.

## Decision

ant finds a hook by its interface, so `func (m *Member) BeforeInsert() error` compiled and never ran (#648). As with `Configure` (#205), opening the database now fails and says how to declare it. That is an error and not a warning because the row the hook was to change or refuse is written without it.

Two kinds of method are not reported:

- **Another library's hook.** GORM calls `BeforeUpdate(*gorm.DB) error` and Bun `BeforeInsert(context.Context, *bun.InsertQuery) error`. A model moved to ant one query at a time has them until the last call is moved. A hook that takes a type of any package other than `context` is taken for one.
- **`Validate`.** `Validate() error` is a common method in Go, for a form or a request, and an application may never have meant ant to call it. Refusing it would stop working programs at an upgrade. Reporting it belongs in antvet, where it can be ignored.
