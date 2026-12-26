# Contributing to Lexy

Thanks for helping. Lexy grows in small, finished steps, so every change should be easy to review and easy to revert.

## Before You Start

- Open an issue for anything larger than a fix, so the approach can be agreed first.
- A change that picks a technology, a pattern or a trade-off comes with an ADR in [`docs/adr`](docs/adr/README.md).

## Setup

| Tool | Used for |
| --- | --- |
| [Go](https://go.dev/dl/) 1.27.5 | Building and testing |
| [Docker](https://docs.docker.com/get-started/get-docker/) with Compose | The local database and the repository tests |
| [golangci-lint](https://golangci-lint.run/docs/welcome/install/) 2.16.0 | `golangci-lint run` |
| [sqlc](https://docs.sqlc.dev/en/latest/overview/install.html) 1.31.1 | `sqlc generate` after changing a query or a migration |
| [Buf](https://buf.build/docs/cli/installation/) 1.76.0 | `buf lint`, `buf format -w` and `buf generate` after changing a contract |
| [Atlas Community](https://atlasgo.io/community-edition) | `atlas migrate hash --dir file://internal/<service>/postgres/migrations` after adding a migration |

## Branches

Branch from `main` and name the branch after the change: `<type>/<short-description>`, for example `feat/inventory-grant` or `fix/duplicate-grant`.

## Commits

```
<type>: <description>
```

- One commit per logical step.
- Lowercase, no scope, no trailing period, at most 100 characters.
- Types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `ci`, `chore`.

```
feat: grant items to a player inventory
fix: ignore a grant that was already applied
docs: add adr for the event bus
```

## Pull Requests

- Fill in the [pull request template](.github/pull_request_template.md).
- The title follows the commit format.
- Keep one topic per pull request.

## Documentation

- Short, direct and objective: every sentence carries a fact, a reason or an instruction.
- Lists and tables over paragraphs. No introductions, restatements or filler.
- The README says what Lexy is and how to start it, in under 500 words. Everything else goes in a guide in `docs`.
- ADRs follow [MADR 4](https://adr.github.io/madr/) and fit on one page.

## Code

- Go code follows [ADR 0005](docs/adr/0005-go-style-and-package-layout.md) and passes `golangci-lint run` and `go test ./...`.
- Names explain the code; comments only explain a reason the code cannot show.
- No dead code and no unused dependencies.
- Tests describe behavior, not implementation.
