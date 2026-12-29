package node

import (
	"context"
	"fmt"
	"os"
	"strings"
	"syscall"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/heketi/heketi/v10/csi/pkg/driver"
	"k8s.io/mount-utils"
)

// mounter is the subset of mount.Interface used by the node service.
type mounter interface {
	Mount(source, target, fstype string, options []string) error
	Unmount(target string) error
	IsLikelyNotMountPoint(file string) (bool, error)
}

// NodeServer implements the CSI node service.
type NodeServer struct {
	csi.UnimplementedNodeServer

	nodeID  string
	mounter mounter
}

// NewNodeServer builds the node service. The node mounts volumes into
// stagingDir; one staging directory is used per volume.
func NewNodeServer(nodeID string, stagingRoot string) (*NodeServer, error) {
	if nodeID == "" {
		return nil, fmt.Errorf("node id is required")
	}
	if stagingRoot == "" {
		stagingRoot = "/var/lib/heketi-csi"
	}
	if err := os.MkdirAll(stagingRoot, 0750); err != nil {
		return nil, fmt.Errorf("unable to create staging root %v: %v", stagingRoot, err)
	}
	return &NodeServer{
		nodeID:  nodeID,
		mounter: mount.New(""),
	}, nil
}

// RegisterNodeServer registers the node service.
func RegisterNodeServer(server driver.Registrar, s *NodeServer) {
	csi.RegisterNodeServer(server.(grpc.ServiceRegistrar), s)
}

// NodeStageVolume mounts the glusterfs volume at a per-volume staging
// path using the FUSE client.
func (s *NodeServer) NodeStageVolume(
	ctx context.Context, req *csi.NodeStageVolumeRequest) (*csi.NodeStageVolumeResponse, error) {
	volID := req.GetVolumeId()
	if volID == "" {
		return nil, status.Error(codes.InvalidArgument, "volume id is required")
	}
	stagePath := req.GetStagingTargetPath()
	if stagePath == "" {
		return nil, status.Error(codes.InvalidArgument, "staging target path is required")
	}
	source, opts, err := mountSource(req.GetVolumeContext())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := os.MkdirAll(stagePath, 0750); err != nil {
		return nil, status.Errorf(codes.Internal, "unable to create staging path: %v", err)
	}
	notMounted, err := s.mounter.IsLikelyNotMountPoint(stagePath)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "staging path check failed: %v", err)
	}
	if !notMounted {
		// already staged (idempotent)
		return &csi.NodeStageVolumeResponse{}, nil
	}
	if err := s.mounter.Mount(source, stagePath, "glusterfs", opts); err != nil {
		return nil, status.Errorf(codes.Internal, "glusterfs mount %v -> %v failed: %v",
			source, stagePath, err)
	}
	return &csi.NodeStageVolumeResponse{}, nil
}

// NodeUnstageVolume unmounts the volume staging path.
func (s *NodeServer) NodeUnstageVolume(
	ctx context.Context, req *csi.NodeUnstageVolumeRequest) (*csi.NodeUnstageVolumeResponse, error) {
	stagePath := req.GetStagingTargetPath()
	if stagePath == "" {
		return nil, status.Error(codes.InvalidArgument, "staging target path is required")
	}
	notMounted, err := s.mounter.IsLikelyNotMountPoint(stagePath)
	if err != nil && !os.IsNotExist(err) {
		return nil, status.Errorf(codes.Internal, "staging path check failed: %v", err)
	}
	if notMounted {
		return &csi.NodeUnstageVolumeResponse{}, nil
	}
	if err := s.mounter.Unmount(stagePath); err != nil {
		return nil, status.Errorf(codes.Internal, "unmount %v failed: %v", stagePath, err)
	}
	_ = os.Remove(stagePath)
	return &csi.NodeUnstageVolumeResponse{}, nil
}

// NodePublishVolume bind mounts the staged volume into the pod.
func (s *NodeServer) NodePublishVolume(
	ctx context.Context, req *csi.NodePublishVolumeRequest) (*csi.NodePublishVolumeResponse, error) {
	stagePath := req.GetStagingTargetPath()
	target := req.GetTargetPath()
	if stagePath == "" || target == "" {
		return nil, status.Error(codes.InvalidArgument, "staging and target paths are required")
	}
	if err := os.MkdirAll(target, 0750); err != nil {
		return nil, status.Errorf(codes.Internal, "unable to create target path: %v", err)
	}
	notMounted, err := s.mounter.IsLikelyNotMountPoint(target)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "target path check failed: %v", err)
	}
	if !notMounted {
		return &csi.NodePublishVolumeResponse{}, nil
	}
	opts := []string{"bind"}
	if req.GetReadonly() {
		opts = append(opts, "ro")
	}
	if err := s.mounter.Mount(stagePath, target, "", opts); err != nil {
		return nil, status.Errorf(codes.Internal, "bind mount %v -> %v failed: %v",
			stagePath, target, err)
	}
	return &csi.NodePublishVolumeResponse{}, nil
}

// NodeUnpublishVolume removes the pod bind mount.
func (s *NodeServer) NodeUnpublishVolume(
	ctx context.Context, req *csi.NodeUnpublishVolumeRequest) (*csi.NodeUnpublishVolumeResponse, error) {
	target := req.GetTargetPath()
	if target == "" {
		return nil, status.Error(codes.InvalidArgument, "target path is required")
	}
	notMounted, err := s.mounter.IsLikelyNotMountPoint(target)
	if err != nil && !os.IsNotExist(err) {
		return nil, status.Errorf(codes.Internal, "target path check failed: %v", err)
	}
	if !notMounted {
		if err := s.mounter.Unmount(target); err != nil {
			return nil, status.Errorf(codes.Internal, "unmount %v failed: %v", target, err)
		}
	}
	_ = os.Remove(target)
	return &csi.NodeUnpublishVolumeResponse{}, nil
}

// NodeGetVolumeStats reports usage for a staged volume.
func (s *NodeServer) NodeGetVolumeStats(
	ctx context.Context, req *csi.NodeGetVolumeStatsRequest) (*csi.NodeGetVolumeStatsResponse, error) {
	volID := req.GetVolumeId()
	path := req.GetVolumePath()
	if volID == "" || path == "" {
		return nil, status.Error(codes.InvalidArgument, "volume id and path are required")
	}
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return nil, status.Errorf(codes.NotFound, "statfs %v failed: %v", path, err)
	}
	return &csi.NodeGetVolumeStatsResponse{
		Usage: []*csi.VolumeUsage{{
			Available: int64(st.Bavail) * int64(st.Bsize),
			Total:     int64(st.Blocks) * int64(st.Bsize),
			Used:      (int64(st.Blocks) - int64(st.Bfree)) * int64(st.Bsize),
			Unit:      csi.VolumeUsage_BYTES,
		}},
	}, nil
}

// NodeExpandVolume verifies that the staged volume reports the new
// capacity. The glusterfs FUSE mount reflects resized volumes
// automatically, so no filesystem resize is needed.
func (s *NodeServer) NodeExpandVolume(
	ctx context.Context, req *csi.NodeExpandVolumeRequest) (*csi.NodeExpandVolumeResponse, error) {
	volID := req.GetVolumeId()
	path := req.GetVolumePath()
	if volID == "" || path == "" {
		return nil, status.Error(codes.InvalidArgument, "volume id and path are required")
	}
	reqGiB := req.GetCapacityRange().GetRequiredBytes() / (1024 * 1024 * 1024)
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return nil, status.Errorf(codes.NotFound, "statfs %v failed: %v", path, err)
	}
	total := int64(st.Blocks) * int64(st.Bsize) / (1024 * 1024 * 1024)
	if total < reqGiB {
		return nil, status.Errorf(codes.Internal,
			"volume %v reports %v GiB, wanted %v GiB", volID, total, reqGiB)
	}
	return &csi.NodeExpandVolumeResponse{
		CapacityBytes: total * 1024 * 1024 * 1024,
	}, nil
}

// NodeGetCapabilities reports node service capabilities.
func (s *NodeServer) NodeGetCapabilities(
	ctx context.Context, req *csi.NodeGetCapabilitiesRequest) (*csi.NodeGetCapabilitiesResponse, error) {
	return &csi.NodeGetCapabilitiesResponse{
		Capabilities: []*csi.NodeServiceCapability{
			{
				Type: &csi.NodeServiceCapability_Rpc{
					Rpc: &csi.NodeServiceCapability_RPC{
						Type: csi.NodeServiceCapability_RPC_STAGE_UNSTAGE_VOLUME,
					},
				},
			},
			{
				Type: &csi.NodeServiceCapability_Rpc{
					Rpc: &csi.NodeServiceCapability_RPC{
						Type: csi.NodeServiceCapability_RPC_EXPAND_VOLUME,
					},
				},
			},
			{
				Type: &csi.NodeServiceCapability_Rpc{
					Rpc: &csi.NodeServiceCapability_RPC{
						Type: csi.NodeServiceCapability_RPC_GET_VOLUME_STATS,
					},
				},
			},
		},
	}, nil
}

// NodeGetInfo identifies this node. No topology is reported: the
// glusterfs cluster is external and all nodes can mount any volume.
func (s *NodeServer) NodeGetInfo(
	ctx context.Context, req *csi.NodeGetInfoRequest) (*csi.NodeGetInfoResponse, error) {
	return &csi.NodeGetInfoResponse{
		NodeId: s.nodeID,
	}, nil
}

// mountSource builds the glusterfs source and mount options from the
// volume context passed down by the controller. All mount hosts are
// placed in the source itself (h1,h2,...:volume); the glusterfs FUSE
// client fails over between them. Do NOT pass a comma separated
// backup-volfile-servers option: mount(8) splits -o values on commas
// and rejects the extra hosts as unknown options.
func mountSource(volumeCtx map[string]string) (string, []string, error) {
	name := volumeCtx["heketiVolumeName"]
	hosts := volumeCtx["mountHosts"]
	if name == "" || hosts == "" {
		return "", nil, fmt.Errorf(
			"volume context is missing heketiVolumeName/mountHosts: %v", volumeCtx)
	}
	hostList := strings.Split(hosts, ",")
	opts := []string{}
	source := strings.Join(hostList, ",") + ":" + name
	return source, opts, nil
}
