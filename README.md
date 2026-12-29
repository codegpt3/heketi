# Heketi — GlusterFS 11 maintenance fork

This is a maintained fork of [heketi/heketi](https://github.com/heketi/heketi)
v10.4.1. The upstream project was archived in 2023; this fork adapts it for
modern GlusterFS releases and standalone (non-Kubernetes) storage clusters.

Heketi provides a RESTful management interface for the life cycle of
GlusterFS volumes: clusters, nodes, devices, bricks and volumes are managed
through a simple API or `heketi-cli`. Heketi automatically places bricks —
and their replicas — across failure domains and manages the underlying LVM
layout of the registered devices.

## Verified environment

| Component | Status |
|---|---|
| GlusterFS 11.1 (CentOS Storage SIG) on Rocky Linux 9.4 | ✅ functional matrix passed |
| GlusterFS 6–10 | historically supported, not re-verified by this fork |

Verified against GlusterFS 11.1: volume create (replica / arbiter /
disperse / none), expand with rebalance, clone (including clone deletion
with zero residual LVM devices), delete, FUSE mount, heal info, db
export/import. See `git log` for the GlusterFS 11 compatibility fixes.

## Scope of this fork

Supported:

* File volumes on standalone GlusterFS clusters, managed over **SSH**
  (the `ssh` and `inject/ssh` executors)
* Volume snapshots (via the gluster CLI on the nodes), clones, expansion
* REST API and `heketi-cli` — unchanged from upstream v10.4.x for file
  volumes, including the bolt database format

Removed (see `docs/admin/block_volume_removal.md` and the commit history):

* Block volumes and gluster-block support (upstream gluster-block is
  archived and unmaintained)
* The Kubernetes/OpenShift executor and all client-go dependencies
  (in-tree GlusterFS provisioning was removed from Kubernetes 1.26)
* `--persistent-volume` / `volume endpoint patch` CLI helpers that served
  the removed in-tree Kubernetes workflow

## Build and test

```console
make            # heketi server + heketi-cli
make test       # unit tests, gofmt/vet checks, mock functional cycle
make vet lint   # static checks
```

Build the container image:

```console
docker build -t heketi:dev -f extras/docker/fromsource/Dockerfile .
```

## Deploy

* Binaries + systemd units: `make install` and `extras/systemd/`
  (`heketi.service`, `heketi-backup.timer`)
* Container image: `extras/docker/fromsource/`
* Configuration example: `etc/heketi.json` (SSH executor)
* Database backups: [docs/admin/backup.md](docs/admin/backup.md)

## Documentation

See the [docs directory](./docs). Administrators should start with the
[admin guide](./docs/admin/readme.md) and the
[API description](./docs/api/api.md).

## License

Heketi is dual licensed under LGPLv3 or GPLv2 (see the license files).
The fork keeps both licenses unchanged.
