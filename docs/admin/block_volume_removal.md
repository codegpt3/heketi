# Block Volume Support Removed

This build of heketi no longer supports block volumes. Block volumes were
implemented on top of the [gluster-block](https://github.com/gluster/gluster-block)
project, which has been archived and is no longer maintained.

## What is affected

* The REST API endpoints under `/blockvolumes` return 404.
* `heketi-cli blockvolume ...` commands no longer exist.
* `heketi-cli volume create --block=true` no longer creates a special
  block hosting volume; the `--block` CLI flag has been removed.
* The volume `blockinfo` data and the `block_volumes_count` Prometheus
  metric are no longer reported.

## Databases that still contain block volumes are refused

To avoid silently hiding data, this build refuses to operate on a database
that still contains block volume entries:

* `heketi-server` will not start and logs an error.
* `heketi db import` rejects JSON dumps that contain a non-empty
  `blockvolumeentries` section.
* `heketi db check` reports any remaining block volumes as inconsistencies.

## How to migrate an existing database

If your old database contains block volumes you must first remove that data
using an older heketi release (v10.4.x still supports block volumes):

1. Stop this build's `heketi-server` (it refuses to start anyway).
2. Run the old heketi release and delete all block volumes via
   `heketi-cli blockvolume delete <id>` (block hosting volumes can be
   deleted afterwards like normal volumes, once empty).
3. Export the database with the old release:

   ```console
   heketi-server db export --dbfile heketi.db --jsonfile dump.json
   ```

4. (Optional cleanup) Edit `dump.json` and remove the `blockvolumeentries`
   members, should any remain.
5. Import into a new database file with this build:

   ```console
   heketi-server db import --dbfile heketi.db.new --jsonfile dump.json
   ```

6. Replace the old db file with `heketi.db.new` and start this build.

Databases that never used block volumes start normally; an empty
`BLOCKVOLUME` bucket is harmless and kept for compatibility.

## Compatibility notes

* File volume REST API, CLI, and database format are unchanged.
* Cluster `block`/`file` flags and the volume `block` field are still
  stored for database compatibility but no longer affect behavior.
* Pending operation type ids for block volume operations are retained so
  old databases remain readable; such pending operations cannot be loaded
  and should be cleaned up with the old release.
