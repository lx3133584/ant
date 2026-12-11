---
id: 192
title: "MySQL data source locations use a fixed UTC clock"
area: dialects
status: active
tags: [mysql, mariadb, dsn, CheckDSN, utc]
issues: [398]
related: [74, 76, 84]
changed_by: []
code: [dialect/mysql/mysql.go]
tests: [dialect/mysql/mysql_test.go]
---

# 192. MySQL data source locations use a fixed UTC clock

**In short:** `Open` accepts the driver's UTC default and explicit fixed UTC locations for MySQL and MariaDB.

## Decision

The driver converts times to the DSN's `loc` before writing the wall clock and uses the same location when reading it. A pool using `loc=Local` can consequently read back the same instant while SQL comparisons with the UTC server clock see a shifted value (#398).

`Open` checks the parsed location before connecting. A fixed zero offset keeps UTC aliases such as `Etc/UTC` working. The process-dependent `Local` setting can change behavior between deployments. Refusing it gives applications an explicit way to decide what to do with their existing stored values. Rewriting the location on connect would silently change how those values are read.

Applications construct the pool they pass to `Wrap` and apply the same settings there. The corresponding ant-docs page is `reference/databases.mdx`.
