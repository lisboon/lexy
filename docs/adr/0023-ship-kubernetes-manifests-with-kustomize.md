---
status: accepted
date: 2026-12-26
decision-makers: lisboon
---

# Ship Kubernetes manifests with Kustomize

## Context and Problem Statement

A studio that wants to run Lexy has to build the images and write its own manifests. How does Lexy reach a cluster, and who applies the migrations?

## Decision Drivers

* The studio reads what it applies.
* Queues and versions change without a stop.
* Nothing new to install, in the cluster or on the laptop.

## Considered Options

* Plain manifests with Kustomize
* Helm chart
* One large YAML file for each version

## Decision Outcome

Chosen option: "Plain manifests with Kustomize". It comes with `kubectl`. The studio points to `deploy/inventory` and `deploy/matchmaking` at a tag, and adds its own queue files.

* A tag `v*` publishes three images on `ghcr.io`, for AMD64 and ARM64: `lexy-inventory`, `lexy-matchmaking` and `lexy-migrations`. The workflow refuses a tag that the manifests do not use.
* Kustomize puts a hash of the content in the name of the ConfigMap, so a changed queue replaces the instances.
* `lexy-migrations` has Atlas and the migrations of both services. Each instance runs it before it starts. Atlas locks the database: one applies and the others wait.
* In the cluster where it runs, Lexy uses the token that Kubernetes gives to its pod and renews.
* An instance waits 5 seconds before it stops, until the cluster no longer sends calls to it.
* PostgreSQL is not included. The one in `examples/kubernetes` is for tests.

### Consequences

* Good, because the example is the test: CI applies it and gets a match with a server.
* Good, because the version before still starts after a newer migration.
* Bad, because during an update both versions use the new tables, so a migration cannot remove what the version before still reads.
* Bad, because the services use a database user that can change tables.
* Bad, because a studio that uses only Helm needs a chart of its own.

### Confirmation

Three migrations started together: one applied them and the others found nothing to do. With calls in progress, replacing the instances made 1 of 224,000 calls fail, and 86 of 127,000 without the 5 seconds. With 20,000 groups in a line, matchmaking used 54 MB.

## Pros and Cons of the Options

### Helm chart

* Good, because it is the most used, and what Agones recommends for its own production installation.
* Bad, because templates are harder to read than manifests, and Lexy has few options to offer.

### One large YAML file for each version

* Good, because one `kubectl apply` installs it.
* Bad, because the queues belong to the studio, which would edit the file at each version.

## More Information

Atlas [recommends its operator](https://atlasgo.io/guides/deploying/k8s-init-container) over running before each instance. It was left out because it is one more program in the cluster. Review this if a migration takes minutes.
