---
status: accepted
date: 2026-12-23
decision-makers: lisboon
---

# Service tokens for game servers

## Context and Problem Statement

Whoever can call `GrantItems` can create items. How does Lexy know that the caller is a dedicated game server?

## Decision Drivers

* A player never gets the credential
* Works on a laptop, in Docker and on Kubernetes
* A credential can be replaced while matches are running

## Considered Options

* Shared service tokens
* Kubernetes service account tokens
* Mutual TLS

## Decision Outcome

Chosen option: "Shared service tokens", sent as `Authorization: Bearer <token>`, because every environment can use them and Unreal only sets a header.

* `LEXY_SERVICE_TOKENS` holds one or more tokens, separated by commas, each with at least 32 characters. Without a valid one the service does not start.
* To replace a token: add the new one to Lexy, move the game servers to it, then remove the old one.
* The token never ships in a client build. Listen servers run on a player's machine, so they cannot hold it.

### Consequences

* Good, because a request without a valid token is refused before its body is read.
* Bad, because Lexy cannot tell which game server made a call.
* Bad, because a leaked token works until it is removed.
* Bad, because the service does not encrypt traffic: outside a private network it needs TLS in front of it.

### Confirmation

Tests in `internal/auth` cover missing, wrong and short tokens, and two valid tokens at once.

## Pros and Cons of the Options

### Kubernetes service account tokens

* Good, because they expire and identify the caller.
* Bad, because they need a cluster, even for local development.

### Mutual TLS

* Good, because both sides are verified and traffic is encrypted.
* Bad, because every game server needs its own certificate, issued and renewed.
