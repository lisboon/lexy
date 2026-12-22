---
status: accepted
date: 2026-12-22
decision-makers: lisboon
---

# Go for the services

## Context and Problem Statement

Lexy runs next to game servers on Kubernetes, and one language keeps it easy to read and contribute to. Which language should the services use?

## Decision Drivers

* Many concurrent connections with little memory
* Fast startup and small container images
* First-class clients for Kubernetes, Agones, PostgreSQL, Redis and NATS

## Considered Options

* Go
* C#
* TypeScript (Node.js)
* Rust

## Decision Outcome

Chosen option: "Go", because it meets every driver and is the language of Agones, Open Match, Nakama and Kubernetes.

### Consequences

* Good, because a service is one static binary in a distroless image.
* Good, because the game infrastructure libraries are native.
* Bad, because C++ and C# game teams meet a new language when extending services.

### Confirmation

Each service image stays under 30 MB.

## Pros and Cons of the Options

### C#

* Good, because Unity teams already know it.
* Bad, because the Kubernetes and Agones ecosystem is thinner.

### TypeScript (Node.js)

* Good, because it is widely known.
* Bad, because each process runs on one event-loop thread and images are larger.

### Rust

* Good, because it has top performance and memory safety.
* Bad, because its learning curve is steeper for contributors.
