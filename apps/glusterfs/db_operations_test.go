//
// Copyright (c) 2018 The heketi Authors
//
// This file is licensed to you under your choice of the GNU Lesser
// General Public License, version 3 or any later version (LGPLv3 or
// later), or the GNU General Public License, version 2 (GPLv2), in all
// cases as published by the Free Software Foundation.
//

package glusterfs

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/boltdb/bolt"
	"github.com/heketi/heketi/v10/pkg/glusterfs/api"
	"github.com/heketi/heketi/v10/pkg/idgen"
	"github.com/heketi/tests"
)

func TestDeleteBricksWithEmptyPath(t *testing.T) {
	tmpfile := tests.Tempfile()
	defer os.Remove(tmpfile)

	app := NewTestApp(tmpfile)
	defer app.Close()

	err := setupSampleDbWithTopology(app,
		1,    // clusters
		3,    // nodes_per_cluster
		1,    // devices_per_node,
		5*TB, // disksize
	)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	var nodeEntry *NodeEntry
	vreq := &api.VolumeCreateRequest{}
	vreq.Size = 100
	vreq.Durability.Type = api.DurabilityReplicate
	vreq.Durability.Replicate.Replica = 3
	// create a few volumes
	for i := 0; i < 15; i++ {
		v := NewVolumeEntryFromRequest(vreq)
		err = v.Create(app.db, app.executor)
		tests.Assert(t, err == nil, "expected err == nil, got:", err)
	}

	// grab a device that has bricks
	var d *DeviceEntry
	var newbrick *BrickEntry
	err = app.db.View(func(tx *bolt.Tx) error {
		dl, err := DeviceList(tx)
		if err != nil {
			return err
		}
		for _, id := range dl {
			d, err = NewDeviceEntryFromId(tx, id)
			if err != nil {
				return err
			}
			if len(d.Bricks) > 0 {
				return nil
			}
		}
		t.Fatalf("should have at least one device with bricks")
		return nil
	})

	// At this point, we have 15 legal bricks on each device and we have
	// made note of a device(node and cluster in corollary) where we will
	// create 25 bricks with empty path.

	// CASE1: use "all" bool to delete empty path bricks from all clusters
	// ====================================================================
	// create bricks in device and set the path empty
	// save device and brick to db
	for i := 0; i < 25; i++ {
		newbrick = d.NewBrickEntry(102400, 1, 2000, idgen.GenUUID())
		newbrick.Info.Path = ""
		d.BrickAdd(newbrick.Id())
		err = app.db.Update(func(tx *bolt.Tx) error {
			err = d.Save(tx)
			tests.Assert(t, err == nil)
			return newbrick.Save(tx)
		})
		tests.Assert(t, err == nil)
	}
	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 40,
		"expected len(d.Bricks) == 40, got:", len(d.Bricks))

	// now delete bricks with empty path
	err = DeleteBricksWithEmptyPath(app.db, true, []string{}, []string{}, []string{})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 15,
		"expected len(d.Bricks) == 15, got:", len(d.Bricks))

	// CASE2: delete empty path bricks from this device
	// ====================================================================
	// create bricks in device and set the path empty
	// save device and brick to db
	for i := 0; i < 25; i++ {
		newbrick = d.NewBrickEntry(102400, 1, 2000, idgen.GenUUID())
		newbrick.Info.Path = ""
		d.BrickAdd(newbrick.Id())
		err = app.db.Update(func(tx *bolt.Tx) error {
			err = d.Save(tx)
			tests.Assert(t, err == nil)
			return newbrick.Save(tx)
		})
		tests.Assert(t, err == nil)
	}
	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 40,
		"expected len(d.Bricks) == 40, got:", len(d.Bricks))

	err = DeleteBricksWithEmptyPath(app.db, false, []string{}, []string{}, []string{d.Info.Id})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 15,
		"expected len(d.Bricks) == 15, got:", len(d.Bricks))

	// CASE3: delete empty path bricks from a node
	// ====================================================================
	// create bricks in device and set the path empty
	// save device and brick to db
	for i := 0; i < 25; i++ {
		newbrick = d.NewBrickEntry(102400, 1, 2000, idgen.GenUUID())
		newbrick.Info.Path = ""
		d.BrickAdd(newbrick.Id())
		err = app.db.Update(func(tx *bolt.Tx) error {
			err = d.Save(tx)
			tests.Assert(t, err == nil)
			return newbrick.Save(tx)
		})
		tests.Assert(t, err == nil)
	}
	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 40,
		"expected len(d.Bricks) == 40, got:", len(d.Bricks))

	err = DeleteBricksWithEmptyPath(app.db, false, []string{}, []string{d.NodeId, d.NodeId}, []string{})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 15,
		"expected len(d.Bricks) == 15, got:", len(d.Bricks))

	// CASE4: delete empty path bricks from a cluster
	// ====================================================================
	// create bricks in device and set the path empty
	// save device and brick to db
	for i := 0; i < 25; i++ {
		newbrick = d.NewBrickEntry(102400, 1, 2000, idgen.GenUUID())
		newbrick.Info.Path = ""
		d.BrickAdd(newbrick.Id())
		err = app.db.Update(func(tx *bolt.Tx) error {
			err = d.Save(tx)
			tests.Assert(t, err == nil)
			return newbrick.Save(tx)
		})
		tests.Assert(t, err == nil)
	}
	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 40,
		"expected len(d.Bricks) == 40, got:", len(d.Bricks))

	err = app.db.View(func(tx *bolt.Tx) error {
		nodeEntry, err = NewNodeEntryFromId(tx, d.NodeId)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	err = DeleteBricksWithEmptyPath(app.db, false, []string{nodeEntry.Info.ClusterId}, []string{d.NodeId}, []string{})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	err = app.db.View(func(tx *bolt.Tx) error {
		d, err = NewDeviceEntryFromId(tx, d.Info.Id)
		return err
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(d.Bricks) == 15,
		"expected len(d.Bricks) == 15, got:", len(d.Bricks))
}

func TestDbDumpInternal(t *testing.T) {
	tmpfile := tests.Tempfile()
	defer os.Remove(tmpfile)

	app := NewTestApp(tmpfile)
	defer app.Close()

	err := setupSampleDbWithTopology(app,
		1,    // clusters
		3,    // nodes_per_cluster
		1,    // devices_per_node,
		5*TB, // disksize
	)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	t.Run("clusterOnly", func(t *testing.T) {
		db, err := dbDumpInternal(app.db)
		tests.Assert(t, err == nil, "expected err == nil, got:", err)
		tests.Assert(t, len(db.Clusters) == 1)
		tests.Assert(t, len(db.Nodes) == 3)
		tests.Assert(t, len(db.Devices) == 3)
		tests.Assert(t, len(db.Volumes) == 0)
		tests.Assert(t, len(db.BlockVolumes) == 0)
		tests.Assert(t, len(db.PendingOperations) == 0)
	})
	t.Run("withVolumes", func(t *testing.T) {
		req := &api.VolumeCreateRequest{}
		req.Size = 100
		// create five volumes
		for i := 0; i < 5; i++ {
			v := NewVolumeEntryFromRequest(req)
			err := v.Create(app.db, app.executor)
			tests.Assert(t, err == nil, "expected err == nil, got:", err)
		}

		db, err := dbDumpInternal(app.db)
		tests.Assert(t, err == nil, "expected err == nil, got:", err)
		tests.Assert(t, len(db.Clusters) == 1)
		tests.Assert(t, len(db.Nodes) == 3)
		tests.Assert(t, len(db.Devices) == 3)
		tests.Assert(t, len(db.Volumes) == 5)
		tests.Assert(t, len(db.BlockVolumes) == 0)
		tests.Assert(t, len(db.PendingOperations) == 0)
	})
	t.Run("withPending", func(t *testing.T) {
		req := &api.VolumeCreateRequest{}
		req.Size = 1
		v := NewVolumeEntryFromRequest(req)
		vcr := NewVolumeCreateOperation(v, app.db)
		err := vcr.Build()
		tests.Assert(t, err == nil, "expected err == nil, got:", err)

		db, err := dbDumpInternal(app.db)
		tests.Assert(t, err == nil, "expected err == nil, got:", err)
		tests.Assert(t, len(db.Clusters) == 1)
		tests.Assert(t, len(db.Nodes) == 3)
		tests.Assert(t, len(db.Devices) == 3)
		tests.Assert(t, len(db.Volumes) == 6)
		tests.Assert(t, len(db.BlockVolumes) == 0)
		tests.Assert(t, len(db.PendingOperations) == 1)
	})
}

func TestDbDumpFileRoundTrip(t *testing.T) {
	tmpfile := tests.Tempfile()
	defer os.Remove(tmpfile)

	app := NewTestApp(tmpfile)
	defer app.Close()

	err := setupSampleDbWithTopology(app,
		1,    // clusters
		3,    // nodes_per_cluster
		1,    // devices_per_node,
		5*TB, // disksize
	)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	vreq := &api.VolumeCreateRequest{}
	vreq.Size = 100
	v := NewVolumeEntryFromRequest(vreq)
	err = v.Create(app.db, app.executor)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	app.Close()

	tmpJson := tests.Tempfile()
	defer os.Remove(tmpJson)

	err = DbDump(tmpJson, tmpfile)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	newDb := tests.Tempfile()
	defer os.Remove(newDb)
	DbCreate(tmpJson, newDb)

	app2 := NewTestApp(newDb)
	defer app.Close()

	db, err := dbDumpInternal(app2.db)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	tests.Assert(t, len(db.Clusters) == 1)
	tests.Assert(t, len(db.Nodes) == 3)
	tests.Assert(t, len(db.Devices) == 3)
	tests.Assert(t, len(db.Volumes) == 1)
	tests.Assert(t, len(db.BlockVolumes) == 0)
	tests.Assert(t, len(db.PendingOperations) == 0)
}

func TestDbCreateRefusesBlockVolumeEntries(t *testing.T) {
	tmpjson := tests.Tempfile()
	defer os.Remove(tmpjson)
	tmpdb := tests.Tempfile() + ".newdb"
	defer os.Remove(tmpdb)

	fp, err := os.OpenFile(tmpjson, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	_, err = fp.WriteString(`{"blockvolumeentries":{"deadbeef":{"id":"deadbeef"}}}`)
	tests.Assert(t, err == nil, "expected err == nil, got:", err)
	err = fp.Close()
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	err = DbCreate(tmpjson, tmpdb)
	tests.Assert(t, err != nil, "expected err != nil, got:", err)
	tests.Assert(t, strings.Contains(err.Error(), "block volume"),
		"expected error to mention block volumes, got:", err)
}

func TestAppRefusesDbWithBlockVolumes(t *testing.T) {
	tmpfile := tests.Tempfile()
	defer os.Remove(tmpfile)

	app := NewTestApp(tmpfile)
	defer app.Close()

	// an empty BLOCKVOLUME bucket is fine
	err := app.assertNoBlockVolumes()
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	// a db that still contains block volume entries must be refused
	err = app.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket([]byte(BOLTDB_BUCKET_BLOCKVOLUME))
		if b == nil {
			return fmt.Errorf("expected %v bucket to exist", BOLTDB_BUCKET_BLOCKVOLUME)
		}
		return b.Put([]byte("deadbeef"), []byte(`{"id":"deadbeef"}`))
	})
	tests.Assert(t, err == nil, "expected err == nil, got:", err)

	err = app.assertNoBlockVolumes()
	tests.Assert(t, err != nil, "expected err != nil, got:", err)
}
