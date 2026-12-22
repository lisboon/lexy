---
status: accepted
date: 2026-12-22
decision-makers: lisboon
---

# Protocol Buffers and ConnectRPC for contracts

## Context and Problem Statement

Game clients, game servers and services need one source of truth for their messages. In Unreal Engine, a gRPC library means building native dependencies for every platform. How should contracts be defined and served?

## Decision Drivers

* One schema generates server code and client types
* Game clients call without extra native libraries
* Breaking changes are caught before release

## Considered Options

* Protocol Buffers with ConnectRPC
* Protocol Buffers with plain gRPC
* REST with OpenAPI

## Decision Outcome

Chosen option: "Protocol Buffers with ConnectRPC", schemas managed by Buf, because Connect serves the same handler over gRPC and over HTTP with JSON: Unreal calls it with `FHttpModule`, services use gRPC.

### Consequences

* Good, because one `.proto` is the contract for every side.
* Bad, because contributors learn Buf and the Connect tooling.

### Confirmation

`buf lint` and `buf breaking` run in CI.

## Pros and Cons of the Options

### Plain gRPC

* Bad, because game clients need native gRPC libraries.

### REST with OpenAPI

* Good, because any HTTP client works.
* Bad, because the schema and the server code drift apart without strict codegen.
