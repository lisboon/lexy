---
status: accepted
date: 2026-12-22
decision-makers: lisboon
---

# Go style and package layout

## Context and Problem Statement

Every service follows the pattern set by the first one. Which style guide and package layout do they share, and what enforces them?

## Decision Drivers

* Style is checked by tools, not debated in review
* The domain never depends on infrastructure
* No package exists before it is needed

## Considered Options

* Domain at the service root, packages split on demand
* Full hexagonal tree from the start (`port`, `command`, `query`, `fake`)

## Decision Outcome

Chosen option: "Domain at the service root, packages split on demand", because it keeps the dependency rule without empty layers.

| Path | Holds | May import |
| --- | --- | --- |
| `internal/<service>` | Domain | Standard library |
| `internal/<service>/application` | Use cases and the interfaces they need | Standard library, its own domain |

* A package is split when it gains a second reason to change.
* Style follows the [Google Go Style Guide](https://google.github.io/styleguide/go/), except that doc comments are optional: a comment only explains what the code cannot show.

### Consequences

* Good, because callers read `inventory.NewGrant` instead of `domain.NewGrant`.
* Bad, because packages move as a service grows.
* Bad, because each service adds its own `depguard` rule for the application package.

### Confirmation

`golangci-lint run` passes with `.golangci.yml`: `gofumpt` formats, `revive` checks names and `depguard` checks imports.

## Pros and Cons of the Options

### Full hexagonal tree from the start

* Good, because every service has the same folders from day one.
* Bad, because one use case would be spread over several packages.
