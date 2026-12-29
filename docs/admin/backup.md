# Backing up the Heketi database

The heketi database (`heketi.db`, bolt format) allows a single writer and
cannot be exported while the server is running: the `db export` tool needs
exclusive access to the file. Backups therefore run in a short stop/start
window. Heketi restarts in a couple of seconds, so the outage is minimal.

## Option 1: scheduled export via systemd timer (recommended)

Two small units perform a full stop → export → start cycle. They expect the
heketi service to be named `heketi` (see `extras/systemd/heketi.service`).

Install `extras/systemd/heketi-backup.service` and
`extras/systemd/heketi-backup.timer` into `/etc/systemd/system/`, then:

```console
systemctl daemon-reload
systemctl enable --now heketi-backup.timer
```

The timer triggers a backup every night at 03:30 by default and keeps the
last 7 JSON dumps in `/var/lib/heketi/backup/` (tune the units to change
schedule or retention).

## Option 2: manual export

```console
systemctl stop heketi
heketi-server db export --dbfile /var/lib/heketi/heketi.db \
    --jsonfile /var/lib/heketi/backup/heketi-$(date +%F).json
systemctl start heketi
```

## Restoring from a backup

The JSON dump is restored with `db import` into a **new** database file:

```console
systemctl stop heketi
heketi-server db import --dbfile /var/lib/heketi/heketi.db.restored \
    --jsonfile /var/lib/heketi/backup/heketi-2026-12-29.json
mv /var/lib/heketi/heketi.db /var/lib/heketi/heketi.db.broken
mv /var/lib/heketi/heketi.db.restored /var/lib/heketi/heketi.db
systemctl start heketi
```

Validate the restored database with `heketi-server db check` and
`heketi-cli topology info` before handing traffic back.

## Notes

* Export the database **before** major maintenance (upgrades, topology
  changes) and store a copy off the storage nodes.
* Databases that still contain block volume entries are refused on import;
  see [block volume removal](./block_volume_removal.md).
* The container image archives the database at every start
  (`heketi-start.sh`, `HEKETI_DB_ARCHIVE_PATH`) — that covers restart
  events but not continuous operation; combine it with this backup
  schedule.
