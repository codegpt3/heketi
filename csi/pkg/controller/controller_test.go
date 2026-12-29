package controller

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/heketi/heketi/v10/pkg/glusterfs/api"
)

type fakeHeketi struct {
	volumes     map[string]*api.VolumeInfoResponse
	nextID      int
	expandCalls int
}

func (f *fakeHeketi) VolumeCreate(req *api.VolumeCreateRequest) (*api.VolumeInfoResponse, error) {
	for _, v := range f.volumes {
		if v.Name == req.Name {
			return nil, fmt.Errorf("volume %v exists", req.Name)
		}
	}
	f.nextID++
	vol := &api.VolumeInfoResponse{}
	vol.Id = fmt.Sprintf("%032d", f.nextID)
	vol.Name = req.Name
	vol.Size = req.Size
	vol.Durability = req.Durability
	vol.Cluster = "c1"
	vol.Mount.GlusterFS.Hosts = []string{"h1", "h2", "h3"}
	vol.Mount.GlusterFS.MountPoint = "h1:" + req.Name
	f.volumes[vol.Id] = vol
	return vol, nil
}

func (f *fakeHeketi) VolumeInfo(id string) (*api.VolumeInfoResponse, error) {
	if v, ok := f.volumes[id]; ok {
		return v, nil
	}
	return nil, fmt.Errorf("Id not found")
}

func (f *fakeHeketi) VolumeExpand(id string, addSize int) (*api.VolumeInfoResponse, error) {
	v, ok := f.volumes[id]
	if !ok {
		return nil, fmt.Errorf("Id not found")
	}
	v.Size += addSize
	f.expandCalls++
	return v, nil
}

func (f *fakeHeketi) VolumeDelete(id string) error {
	if _, ok := f.volumes[id]; !ok {
		return fmt.Errorf("Id not found")
	}
	delete(f.volumes, id)
	return nil
}

func (f *fakeHeketi) VolumeList() (*api.VolumeListResponse, error) {
	list := &api.VolumeListResponse{}
	for id := range f.volumes {
		list.Volumes = append(list.Volumes, id)
	}
	return list, nil
}

func newTestController() *ControllerServer {
	return &ControllerServer{heketi: &fakeHeketi{volumes: map[string]*api.VolumeInfoResponse{}}}
}

func makeCreateReq(name string, sizeGiB int64, params map[string]string) *csi.CreateVolumeRequest {
	return &csi.CreateVolumeRequest{
		Name: name,
		VolumeCapabilities: []*csi.VolumeCapability{{
			AccessType: &csi.VolumeCapability_Mount{
				Mount: &csi.VolumeCapability_MountVolume{},
			},
			AccessMode: &csi.VolumeCapability_AccessMode{
				Mode: csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER,
			},
		}},
		CapacityRange: &csi.CapacityRange{
			RequiredBytes: sizeGiB * 1024 * 1024 * 1024,
		},
		Parameters: params,
	}
}

func TestCreateVolumeBasic(t *testing.T) {
	s := newTestController()
	resp, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 5, nil))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if resp.Volume.CapacityBytes != 5*1024*1024*1024 {
		t.Fatalf("capacity: %v", resp.Volume.CapacityBytes)
	}
	if resp.Volume.VolumeContext["heketiVolumeName"] != "pvc-1" {
		t.Fatalf("context: %v", resp.Volume.VolumeContext)
	}
	if resp.Volume.VolumeContext["mountHosts"] != "h1,h2,h3" {
		t.Fatalf("mount hosts: %v", resp.Volume.VolumeContext)
	}
}

func TestCreateVolumeIdempotent(t *testing.T) {
	s := newTestController()
	if _, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 5, nil)); err != nil {
		t.Fatalf("first create: %v", err)
	}
	// same size returns the same volume
	resp, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 5, nil))
	if err != nil {
		t.Fatalf("idempotent create: %v", err)
	}
	if resp.Volume.CapacityBytes != 5*1024*1024*1024 {
		t.Fatalf("capacity mismatch: %v", resp.Volume.CapacityBytes)
	}
	// larger size also succeeds (created with the requested size)
	resp, err = s.CreateVolume(context.Background(), makeCreateReq("pvc-2", 8, nil))
	if err != nil {
		t.Fatalf("second volume: %v", err)
	}
	if resp.Volume.CapacityBytes != 8*1024*1024*1024 {
		t.Fatalf("second capacity: %v", resp.Volume.CapacityBytes)
	}
}

func TestCreateVolumeExistingSmallerFails(t *testing.T) {
	s := newTestController()
	if _, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 5, nil)); err != nil {
		t.Fatalf("create: %v", err)
	}
	_, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 8, nil))
	if err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("expected exists error, got: %v", err)
	}
}

func TestCreateVolumeParameters(t *testing.T) {
	s := newTestController()
	params := map[string]string{
		"replica":                "3",
		"snapshot-factor":        "1.5",
		"gluster-volume-options": "user.heketi.arbiter true",
	}
	// the fake stores the durability; verify no error and replica parsed
	resp, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 5, params))
	if err != nil {
		t.Fatalf("create with params: %v", err)
	}
	fake := s.heketi.(*fakeHeketi)
	vol := fake.volumes[resp.Volume.VolumeId]
	if vol.Durability.Replicate.Replica != 3 {
		t.Fatalf("replica not applied: %+v", vol.Durability)
	}
}

func TestDeleteVolumeIdempotent(t *testing.T) {
	s := newTestController()
	resp, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 5, nil))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	id := resp.Volume.VolumeId
	if _, err := s.DeleteVolume(context.Background(), &csi.DeleteVolumeRequest{VolumeId: id}); err != nil {
		t.Fatalf("delete: %v", err)
	}
	// deleting a missing volume is a success
	if _, err := s.DeleteVolume(context.Background(), &csi.DeleteVolumeRequest{VolumeId: id}); err != nil {
		t.Fatalf("idempotent delete: %v", err)
	}
}

func TestControllerExpandVolume(t *testing.T) {
	s := newTestController()
	resp, err := s.CreateVolume(context.Background(), makeCreateReq("pvc-1", 5, nil))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	id := resp.Volume.VolumeId
	// same size: no expand call
	eresp, err := s.ControllerExpandVolume(context.Background(), &csi.ControllerExpandVolumeRequest{
		VolumeId:      id,
		CapacityRange: &csi.CapacityRange{RequiredBytes: 5 * 1024 * 1024 * 1024},
	})
	if err != nil {
		t.Fatalf("expand same size: %v", err)
	}
	if eresp.CapacityBytes != 5*1024*1024*1024 {
		t.Fatalf("capacity: %v", eresp.CapacityBytes)
	}
	if fake := s.heketi.(*fakeHeketi); fake.expandCalls != 0 {
		t.Fatal("no expand call expected for same size")
	}
	// grow to 8
	eresp, err = s.ControllerExpandVolume(context.Background(), &csi.ControllerExpandVolumeRequest{
		VolumeId:      id,
		CapacityRange: &csi.CapacityRange{RequiredBytes: 8 * 1024 * 1024 * 1024},
	})
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	if eresp.CapacityBytes != 8*1024*1024*1024 {
		t.Fatalf("expanded capacity: %v", eresp.CapacityBytes)
	}
	if fake := s.heketi.(*fakeHeketi); fake.expandCalls != 1 {
		t.Fatal("one expand call expected")
	}
	if !eresp.NodeExpansionRequired {
		t.Fatal("node expansion must be required")
	}
}
