---
id: 179
title: "Time-ordered IDs increase within a millisecond"
area: models
status: active
tags: [ids.UUIDv7, ids.UUID, ids.ULID, monotonic, uuid, keys]
issues: [353]
related: [168]
changed_by: []
code: [ids/ids.go]
tests: [ids/ids_test.go]
---

# 179. Time-ordered IDs increase within a millisecond

**In short:** `ids.UUIDv7`, `ids.UUID` and `ids.ULID` strictly increase within one process, including in a burst within one millisecond. A 12-bit sub-millisecond sequence sits after the UUID version and at the start of the ULID random part.

## Decision

Decision 168 put a millisecond timestamp before random bits. Keys made in the same millisecond therefore sorted randomly, giving a primary-key index no better locality than a random UUID in a tight loop (#353).

The generators now share a clock guard. It reads the fraction of the current millisecond in units of 256 nanoseconds, and returns the previous millisecond-and-fraction pair plus one whenever the clock's pair is not greater. The 48-bit millisecond and 12-bit fraction stay strictly increasing; when a millisecond's 4096 fractions are exhausted, the sequence rolls into the next millisecond rather than waiting or repeating. A mutex covers only this calculation, not the entropy read.

For UUIDv7, the fraction occupies the 12 bits of `rand_a` after the version, as in RFC 9562 section 6.2 method 3. The variant and every other random bit stay unchanged, and `UUID` is the same value as text. For ULID, it occupies the first 12 bits after the timestamp, leaving the remaining 68 random bits. Both text and binary forms retain their existing layouts and lengths.

Rejected: keeping random bits immediately after the timestamp. That only orders keys made in different milliseconds, which is precisely the bulk-insert case that needs help. Sleeping after 4096 values was rejected too: rolling the sequence into the next millisecond keeps a bounded, valid value without stopping a hot generator.
