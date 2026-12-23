---
status: accepted
date: 2026-12-22
decision-makers: lisboon
---

# PostgreSQL access with pgx, sqlc and Atlas

## Context and Problem Statement

A grant must be applied exactly once, even when requests are retried or arrive together. How do services read, write, migrate and test their PostgreSQL data?

## Decision Drivers

* The SQL, its locks and its transactions are visible in review
* Domain rules stay in Go
* Tests run against the real database

## Considered Options

* pgx with sqlc
* An ORM (GORM, Ent)
* Handwritten pgx queries

## Decision Outcome

Chosen option: "pgx with sqlc", because the queries are plain SQL and the Go code for them is generated and typed.

* Each service keeps its repository, queries and migrations in `internal/<service>/postgres`.
* Atlas Community applies the versioned SQL migrations.
* testcontainers-go starts PostgreSQL for the repository tests.
* A write locks the player's row, records the grant id, then loads, changes and saves the inventory in one transaction.

### Consequences

* Good, because the unique grant id and the row lock make retries and concurrent grants safe.
* Bad, because grants for the same player run one at a time.
* Bad, because the repository tests need Docker, and testcontainers-go adds many indirect modules to `go.mod`.

### Confirmation

CI runs `sqlc diff` and the repository tests, which include concurrent grants.

## Pros and Cons of the Options

### An ORM

* Good, because simple reads and writes need no SQL.
* Bad, because locks and transactions are hidden behind its API.

### Handwritten pgx queries

* Good, because there is no code generation step.
* Bad, because parameters and row scanning are only checked at run time.
