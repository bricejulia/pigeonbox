# Kubernetes

Plain manifests with [Kustomize](https://kustomize.io): `kubectl apply -k`.

| Directory | What |
|---|---|
| [`base/`](base) | Namespace `pigeonbox`, StatefulSet (1 replica) + 5 Gi PVC, ClusterIP Service for HTTP, LoadBalancer Service for SMTP |
| [`litestream/`](litestream) | `base` + continuous backup of the SQLite database to S3-compatible storage with [Litestream](https://litestream.io), and automatic restore on an empty volume |

## Install

```sh
kubectl create namespace pigeonbox
kubectl -n pigeonbox create secret generic pigeonbox \
  --from-literal=PIGEONBOX_OIDC_CLIENT_SECRET='…' \
  --from-literal=PIGEONBOX_SECRET_KEY="$(head -c 32 /dev/urandom | base64)"
# edit base/configmap.yaml (base URL, issuer, client ID, admin emails, SMTP address), then:
kubectl apply -k base          # or: kubectl apply -k litestream
```

Keep a copy of `PIGEONBOX_SECRET_KEY` somewhere safe (password manager, secret store). It encrypts every inbox's SMTP password. Lose it, and each inbox's password must be rotated in its settings.

- **HTTP** (`pigeonbox:8025`): put it behind your ingress or gateway on `PIGEONBOX_BASE_URL`, with response buffering off for live updates (nginx ingress: `nginx.ingress.kubernetes.io/proxy-buffering: "off"`). Don't expose `/metrics` publicly; the pod has `prometheus.io/*` annotations for in-cluster scraping.
- **SMTP** (`pigeonbox-smtp:1025`): TCP, so a LoadBalancer, not an ingress. Point `PIGEONBOX_SMTP_PUBLIC_ADDR` at its address so inbox settings show the right host. Restrict senders with `loadBalancerSourceRanges` where supported.
- **One replica only**: SQLite and the in-process event bus. Don't scale the StatefulSet (see the scaling section of the docs).
- The container runs as uid 65532 with a read-only root filesystem, all capabilities dropped and `RuntimeDefault` seccomp.

## Backups with Litestream

```sh
kubectl -n pigeonbox create secret generic pigeonbox-litestream \
  --from-literal=LITESTREAM_ACCESS_KEY_ID=… --from-literal=LITESTREAM_SECRET_ACCESS_KEY=…
# set bucket/path/region (and endpoint for S3-compatible storage) in litestream/litestream-config.yaml
kubectl apply -k litestream
```

- A sidecar (`litestream replicate`) streams every database change to the bucket (about 1 s behind).
- An init container (`litestream restore -if-db-not-exists -if-replica-exists`) runs before pigeonbox starts:
  - **existing volume**: does nothing;
  - **empty volume** (new node, lost or recreated PVC): restores the latest copy from the bucket;
  - **empty bucket** (first install): does nothing.

### Restore drill

To check your backups, or to recover after losing the volume:

```sh
kubectl -n pigeonbox delete statefulset pigeonbox
kubectl -n pigeonbox delete pvc data-pigeonbox-0      # simulates losing the disk
kubectl apply -k litestream
kubectl -n pigeonbox logs pigeonbox-0 -c litestream-restore
```

Inboxes, users, grants, tokens and messages come back. SMTP credentials keep working only if `PIGEONBOX_SECRET_KEY` is set in the `pigeonbox` Secret: Litestream doesn't back up a key file generated on the volume.

To restore a point in time or to another place, run Litestream yourself, e.g. `litestream restore -o pigeonbox.db -timestamp 2026-01-02T03:04:05Z s3://bucket/pigeonbox`.
