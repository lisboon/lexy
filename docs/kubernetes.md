# Run on Kubernetes

Requires Kubernetes 1.30 or later and PostgreSQL 18, with one database for each service. The user of each database must own it: the migrations create a schema and tables.

Create one secret for each service, in the namespace of your fleets:

```bash
kubectl create secret generic lexy-matchmaking \
  --from-literal=LEXY_DATABASE_URL="postgres://user:password@host:5432/matchmaking" \
  --from-literal=LEXY_SERVICE_TOKENS="$(openssl rand -hex 32)"
```

Next to your queue files, write a `kustomization.yaml` and run `kubectl apply -k .`:

```yaml
resources:
  - https://github.com/lisboon/lexy//deploy/inventory?ref=v0.1.1
  - https://github.com/lisboon/lexy//deploy/matchmaking?ref=v0.1.1
configMapGenerator:
  - name: lexy-queues
    files: [duel.yaml, clusters.yaml]
    literals:
      - LEXY_QUEUE_FILES=/queues/duel.yaml
      - LEXY_CLUSTER_FILE=/queues/clusters.yaml
```

* Game servers in the cluster call `http://lexy-inventory:8080` and `http://lexy-matchmaking:8080`. Outside it, use your ingress, with TLS.
* To change a queue or the version, edit the files and apply again. The instances are replaced one by one, and each new one applies the migrations before it starts.
* To add the first fleet or the first regions to a queue, stop every instance before you apply. Applying starts them again:

  ```bash
  kubectl scale deployment/lexy-matchmaking --replicas=0
  kubectl wait --for=delete pod --selector app=lexy-matchmaking --timeout=60s
  ```

* Leave out a service that you do not use. Leave out `LEXY_CLUSTER_FILE` if no queue has a `fleet`.
* For [match events](events.md), run NATS and add `LEXY_NATS_URL` to the secret of matchmaking.
* The [configuration](operation.md#configuration) has the other variables, and [Game Servers](game-servers.md) the cluster file.
