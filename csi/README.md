# heketi CSI driver

Thin CSI driver that provides Kubernetes with dynamic provisioning of
GlusterFS volumes managed by [heketi](..). The driver implements no
storage logic itself:

- the **controller** service forwards create/delete/expand requests to
  the heketi REST API (one heketi volume per PVC)
- the **node** service mounts volumes with the glusterfs FUSE client
  and bind mounts them into pods (RWX capable)

## Build

From the repository root:

```console
cd csi && go build ./...
```

The driver is an independent Go module; it only depends on the CSI
spec, grpc and k8s.io/mount-utils (no client-go).

## Deploy

1. Create the heketi access secret (see `deploy/30-storageclass.yaml`).
2. Apply the manifests in order:

```console
kubectl apply -f csi/deploy/
```

3. Use the `heketi-glusterfs` storage class in a PVC. Storage class
   parameters map directly to heketi volume options (`replica`,
   `durability`, `disperse-data`, `redundancy`, `snapshot-factor`,
   `gluster-volume-options`).

Nodes must have the glusterfs FUSE client installed
(`glusterfs-fuse` package).

## Requirements

- Kubernetes 1.28+ (CSI sidecar versions)
- heketi server reachable from the controller pod
- glusterfs client on every node

## Status

Version 0.1.0: create/delete/expand verified against a GlusterFS 11
cluster; snapshot CSI calls are not implemented (manage snapshots via
heketi CLI).
