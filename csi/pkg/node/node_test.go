package node

import (
	"fmt"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
)

type fakeMounter struct {
	mounts   map[string]string // target -> source
	failNext error
}

func newFakeMounter() *fakeMounter {
	return &fakeMounter{mounts: map[string]string{}}
}

func (f *fakeMounter) Mount(source, target, fstype string, options []string) error {
	if f.failNext != nil {
		err := f.failNext
		f.failNext = nil
		return err
	}
	f.mounts[target] = source
	return nil
}

func (f *fakeMounter) Unmount(target string) error {
	if _, ok := f.mounts[target]; !ok {
		return fmt.Errorf("not mounted: %v", target)
	}
	delete(f.mounts, target)
	return nil
}

func (f *fakeMounter) IsLikelyNotMountPoint(file string) (bool, error) {
	_, mounted := f.mounts[file]
	return !mounted, nil
}

func newTestNode(t *testing.T) *NodeServer {
	s := &NodeServer{nodeID: "node1", mounter: newFakeMounter()}
	return s
}

func volumeCtx() map[string]string {
	return map[string]string{
		"heketiVolumeId":   "abc",
		"heketiVolumeName": "pvc-1",
		"mountHosts":       "h1,h2,h3",
	}
}

func TestNodeStageAndPublish(t *testing.T) {
	s := newTestNode(t)
	stage := t.TempDir() + "/stage/abc"
	target := t.TempDir() + "/pods/pod1/vol"
	if _, err := s.NodeStageVolume(t.Context(), &csi.NodeStageVolumeRequest{
		VolumeId:          "abc",
		StagingTargetPath: stage,
		VolumeContext:     volumeCtx(),
	}); err != nil {
		t.Fatalf("stage: %v", err)
	}
	m := s.mounter.(*fakeMounter)
	if src := m.mounts[stage]; src != "h1,h2,h3:pvc-1" {
		t.Fatalf("stage source: %q", src)
	}
	if _, err := s.NodePublishVolume(t.Context(), &csi.NodePublishVolumeRequest{
		VolumeId:          "abc",
		StagingTargetPath: stage,
		TargetPath:        target,
		VolumeContext:     volumeCtx(),
	}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if src := m.mounts[target]; src != stage {
		t.Fatalf("publish source: %q", src)
	}
	// unpublish + unstage
	if _, err := s.NodeUnpublishVolume(t.Context(), &csi.NodeUnpublishVolumeRequest{
		VolumeId:   "abc",
		TargetPath: target,
	}); err != nil {
		t.Fatalf("unpublish: %v", err)
	}
	if _, err := s.NodeUnstageVolume(t.Context(), &csi.NodeUnstageVolumeRequest{
		VolumeId:          "abc",
		StagingTargetPath: stage,
	}); err != nil {
		t.Fatalf("unstage: %v", err)
	}
	if len(m.mounts) != 0 {
		t.Fatalf("mounts left: %v", m.mounts)
	}
}

func TestNodeStageIdempotent(t *testing.T) {
	s := newTestNode(t)
	stage := t.TempDir() + "/stage/abc"
	req := &csi.NodeStageVolumeRequest{
		VolumeId:          "abc",
		StagingTargetPath: stage,
		VolumeContext:     volumeCtx(),
	}
	if _, err := s.NodeStageVolume(t.Context(), req); err != nil {
		t.Fatalf("stage 1: %v", err)
	}
	if _, err := s.NodeStageVolume(t.Context(), req); err != nil {
		t.Fatalf("stage 2 (idempotent): %v", err)
	}
}

func TestNodeStageMissingContext(t *testing.T) {
	s := newTestNode(t)
	stage := t.TempDir() + "/stage/abc"
	_, err := s.NodeStageVolume(t.Context(), &csi.NodeStageVolumeRequest{
		VolumeId:          "abc",
		StagingTargetPath: stage,
		VolumeContext:     map[string]string{"heketiVolumeId": "abc"},
	})
	if err == nil {
		t.Fatal("expected error for missing mount context")
	}
}

func TestMountSource(t *testing.T) {
	src, opts, err := mountSource(map[string]string{
		"heketiVolumeName": "vol", "mountHosts": "h1,h2,h3"})
	if err != nil {
		t.Fatalf("mountSource: %v", err)
	}
	if src != "h1,h2,h3:vol" {
		t.Fatalf("source: %q", src)
	}
	if len(opts) != 0 {
		t.Fatalf("opts: %v", opts)
	}
	// single host: no backup option
	src, opts, err = mountSource(map[string]string{
		"heketiVolumeName": "vol", "mountHosts": "h1"})
	if err != nil || src != "h1:vol" || len(opts) != 0 {
		t.Fatalf("single host: %q %v %v", src, opts, err)
	}
}
