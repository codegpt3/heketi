package controller

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/heketi/heketi/v10/csi/pkg/config"
	"github.com/heketi/heketi/v10/csi/pkg/driver"
	"github.com/heketi/heketi/v10/csi/pkg/heketiclient"
	"github.com/heketi/heketi/v10/pkg/glusterfs/api"
)

// ControllerServer implements the CSI controller service on top of the
// heketi REST API.
type ControllerServer struct {
	csi.UnimplementedControllerServer

	heketi heketiclient.Client
}

// NewControllerServer builds the controller service.
func NewControllerServer(cfg *config.Config) (*ControllerServer, error) {
	client, err := heketiclient.New(cfg.HeketiURL, cfg.HeketiUser, cfg.HeketiKey)
	if err != nil {
		return nil, err
	}
	return &ControllerServer{heketi: client}, nil
}

// RegisterControllerServer registers the controller service.
func RegisterControllerServer(server driver.Registrar, s *ControllerServer) {
	csi.RegisterControllerServer(server.(grpc.ServiceRegistrar), s)
}

// CreateVolume creates (or returns the existing) heketi volume for the
// given request name.
func (s *ControllerServer) CreateVolume(
	ctx context.Context, req *csi.CreateVolumeRequest) (*csi.CreateVolumeResponse, error) {
	if req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "volume name is required")
	}
	if len(req.GetVolumeCapabilities()) == 0 {
		return nil, status.Error(codes.InvalidArgument, "volume capabilities are required")
	}
	reqGiB := req.GetCapacityRange().GetRequiredBytes() / (1024 * 1024 * 1024)
	if reqGiB == 0 {
		reqGiB = 1
	}
	for _, cap := range req.GetVolumeCapabilities() {
		if err := validateVolumeCapability(cap); err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	// idempotency: check for an existing volume with this name
	if existing, err := s.findVolumeByName(req.GetName()); err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	} else if existing != nil {
		if int64(existing.Size) < reqGiB {
			return nil, status.Errorf(codes.AlreadyExists,
				"volume %v exists with a smaller size (%v < %v)",
				req.GetName(), existing.Size, reqGiB)
		}
		return &csi.CreateVolumeResponse{
			Volume: volumeToCSI(existing),
		}, nil
	}

	vcr := &api.VolumeCreateRequest{
		Name: req.GetName(),
		Size: int(reqGiB),
	}
	if err := applyParameters(vcr, req.GetParameters()); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	vol, err := s.heketi.VolumeCreate(vcr)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "heketi volume create failed: %v", err)
	}
	return &csi.CreateVolumeResponse{Volume: volumeToCSI(vol)}, nil
}

// DeleteVolume deletes the heketi volume. Missing volumes are treated
// as deleted (idempotency).
func (s *ControllerServer) DeleteVolume(
	ctx context.Context, req *csi.DeleteVolumeRequest) (*csi.DeleteVolumeResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "volume id is required")
	}
	err := s.heketi.VolumeDelete(req.GetVolumeId())
	if err != nil {
		if strings.Contains(err.Error(), "does not exist") ||
			strings.Contains(err.Error(), "Id not found") {
			return &csi.DeleteVolumeResponse{}, nil
		}
		return nil, status.Errorf(codes.Internal, "heketi volume delete failed: %v", err)
	}
	return &csi.DeleteVolumeResponse{}, nil
}

// ControllerPublishVolume is not needed: glusterfs volumes are mounted
// by each node directly (no attach step).
func (s *ControllerServer) ControllerPublishVolume(
	ctx context.Context, req *csi.ControllerPublishVolumeRequest) (*csi.ControllerPublishVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "glusterfs requires no controller publish")
}

// ControllerUnpublishVolume is not needed.
func (s *ControllerServer) ControllerUnpublishVolume(
	ctx context.Context, req *csi.ControllerUnpublishVolumeRequest) (*csi.ControllerUnpublishVolumeResponse, error) {
	return nil, status.Error(codes.Unimplemented, "glusterfs requires no controller unpublish")
}

// ControllerExpandVolume grows the heketi volume online.
func (s *ControllerServer) ControllerExpandVolume(
	ctx context.Context, req *csi.ControllerExpandVolumeRequest) (*csi.ControllerExpandVolumeResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "volume id is required")
	}
	reqGiB := req.GetCapacityRange().GetRequiredBytes() / (1024 * 1024 * 1024)
	if reqGiB == 0 {
		return nil, status.Error(codes.InvalidArgument, "capacity is required")
	}
	vol, err := s.heketi.VolumeInfo(req.GetVolumeId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "heketi volume info failed: %v", err)
	}
	if reqGiB <= int64(vol.Size) {
		return &csi.ControllerExpandVolumeResponse{
			CapacityBytes:         int64(vol.Size) * 1024 * 1024 * 1024,
			NodeExpansionRequired: true,
		}, nil
	}
	vol, err = s.heketi.VolumeExpand(req.GetVolumeId(), int(reqGiB-int64(vol.Size)))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "heketi volume expand failed: %v", err)
	}
	return &csi.ControllerExpandVolumeResponse{
		CapacityBytes:         int64(vol.Size) * 1024 * 1024 * 1024,
		NodeExpansionRequired: true,
	}, nil
}

// ControllerGetCapabilities reports what the controller supports.
func (s *ControllerServer) ControllerGetCapabilities(
	ctx context.Context, req *csi.ControllerGetCapabilitiesRequest) (*csi.ControllerGetCapabilitiesResponse, error) {
	return &csi.ControllerGetCapabilitiesResponse{
		Capabilities: []*csi.ControllerServiceCapability{
			capFor(csi.ControllerServiceCapability_RPC_CREATE_DELETE_VOLUME),
			capFor(csi.ControllerServiceCapability_RPC_EXPAND_VOLUME),
		},
	}, nil
}

// GetCapacity is not supported (topology is not implemented).
func (s *ControllerServer) GetCapacity(
	ctx context.Context, req *csi.GetCapacityRequest) (*csi.GetCapacityResponse, error) {
	return nil, status.Error(codes.Unimplemented, "GetCapacity is not supported")
}

// ListVolumes is not supported; external provisioner does not need it.
func (s *ControllerServer) ListVolumes(
	ctx context.Context, req *csi.ListVolumesRequest) (*csi.ListVolumesResponse, error) {
	return nil, status.Error(codes.Unimplemented, "ListVolumes is not supported")
}

// CreateSnapshot is not supported.
func (s *ControllerServer) CreateSnapshot(
	ctx context.Context, req *csi.CreateSnapshotRequest) (*csi.CreateSnapshotResponse, error) {
	return nil, status.Error(codes.Unimplemented, "snapshots are managed via heketi directly")
}

// DeleteSnapshot is not supported.
func (s *ControllerServer) DeleteSnapshot(
	ctx context.Context, req *csi.DeleteSnapshotRequest) (*csi.DeleteSnapshotResponse, error) {
	return nil, status.Error(codes.Unimplemented, "snapshots are managed via heketi directly")
}

// ValidateVolumeCapabilities validates that the volume can be used as
// requested.
func (s *ControllerServer) ValidateVolumeCapabilities(
	ctx context.Context, req *csi.ValidateVolumeCapabilitiesRequest) (*csi.ValidateVolumeCapabilitiesResponse, error) {
	if req.GetVolumeId() == "" {
		return nil, status.Error(codes.InvalidArgument, "volume id is required")
	}
	if _, err := s.heketi.VolumeInfo(req.GetVolumeId()); err != nil {
		return nil, status.Errorf(codes.NotFound, "volume %v: %v", req.GetVolumeId(), err)
	}
	for _, cap := range req.GetVolumeCapabilities() {
		if err := validateVolumeCapability(cap); err != nil {
			return &csi.ValidateVolumeCapabilitiesResponse{
				Message: err.Error(),
			}, nil
		}
	}
	return &csi.ValidateVolumeCapabilitiesResponse{
		Confirmed: &csi.ValidateVolumeCapabilitiesResponse_Confirmed{
			VolumeCapabilities: req.GetVolumeCapabilities(),
		},
	}, nil
}

func (s *ControllerServer) findVolumeByName(name string) (*api.VolumeInfoResponse, error) {
	list, err := s.heketi.VolumeList()
	if err != nil {
		return nil, err
	}
	for _, id := range list.Volumes {
		vol, err := s.heketi.VolumeInfo(id)
		if err != nil {
			continue
		}
		if vol.Name == name {
			return vol, nil
		}
	}
	return nil, nil
}

func volumeToCSI(vol *api.VolumeInfoResponse) *csi.Volume {
	ctx := map[string]string{
		"heketiVolumeId":   vol.Id,
		"heketiVolumeName": vol.Name,
		"mountHosts":       strings.Join(vol.Mount.GlusterFS.Hosts, ","),
	}
	if m := vol.Mount.GlusterFS.MountPoint; m != "" {
		ctx["mountPoint"] = m
	}
	return &csi.Volume{
		VolumeId:      vol.Id,
		CapacityBytes: int64(vol.Size) * 1024 * 1024 * 1024,
		VolumeContext: ctx,
	}
}

func validateVolumeCapability(cap *csi.VolumeCapability) error {
	if cap == nil {
		return fmt.Errorf("volume capability is required")
	}
	access := cap.GetAccessMode()
	if access == nil {
		return fmt.Errorf("access mode is required")
	}
	switch access.GetMode() {
	case csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
		csi.VolumeCapability_AccessMode_SINGLE_NODE_READER_ONLY,
		csi.VolumeCapability_AccessMode_MULTI_NODE_READER_ONLY,
		csi.VolumeCapability_AccessMode_MULTI_NODE_SINGLE_WRITER,
		csi.VolumeCapability_AccessMode_MULTI_NODE_MULTI_WRITER:
		return nil
	default:
		return fmt.Errorf("unsupported access mode %v", access.GetMode())
	}
}

func applyParameters(vcr *api.VolumeCreateRequest, params map[string]string) error {
	for k, v := range params {
		switch strings.ToLower(k) {
		case "replica":
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("invalid replica %q", v)
			}
			vcr.Durability.Type = api.DurabilityReplicate
			vcr.Durability.Replicate.Replica = n
		case "durability":
			switch strings.ToLower(v) {
			case "replicate", "none", "disperse":
				vcr.Durability.Type = api.DurabilityType(v)
			default:
				return fmt.Errorf("invalid durability %q: replicate, disperse or none", v)
			}
		case "disperse-data":
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("invalid disperse-data %q", v)
			}
			vcr.Durability.Type = api.DurabilityEC
			vcr.Durability.Disperse.Data = n
		case "redundancy":
			n, err := strconv.Atoi(v)
			if err != nil {
				return fmt.Errorf("invalid redundancy %q", v)
			}
			vcr.Durability.Type = api.DurabilityEC
			vcr.Durability.Disperse.Redundancy = n
		case "snapshot-factor":
			f, err := strconv.ParseFloat(v, 32)
			if err != nil {
				return fmt.Errorf("invalid snapshot-factor %q", v)
			}
			vcr.Snapshot.Factor = float32(f)
			if vcr.Snapshot.Factor > 1.0 {
				vcr.Snapshot.Enable = true
			}
		case "gluster-volume-options":
			vcr.GlusterVolumeOptions = strings.Split(v, ",")
		case "clusters":
			vcr.Clusters = strings.Split(v, ",")
		default:
			// unknown parameters are ignored to stay forward compatible
		}
	}
	return nil
}

func capFor(rpc csi.ControllerServiceCapability_RPC_Type) *csi.ControllerServiceCapability {
	return &csi.ControllerServiceCapability{
		Type: &csi.ControllerServiceCapability_Rpc{
			Rpc: &csi.ControllerServiceCapability_RPC{Type: rpc},
		},
	}
}
