package controller

import (
	"context"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/heketi/heketi/v10/csi/pkg/driver"
)

// IdentityServer implements the CSI identity service.
type IdentityServer struct {
	csi.UnimplementedIdentityServer
}

// NewIdentityServer builds the identity service.
func NewIdentityServer() *IdentityServer {
	return &IdentityServer{}
}

// RegisterIdentityServer registers the identity service on the server.
func RegisterIdentityServer(server driver.Registrar, s *IdentityServer) {
	csi.RegisterIdentityServer(server.(grpc.ServiceRegistrar), s)
}

// GetPluginInfo returns driver identity.
func (s *IdentityServer) GetPluginInfo(
	ctx context.Context, req *csi.GetPluginInfoRequest) (*csi.GetPluginInfoResponse, error) {
	return &csi.GetPluginInfoResponse{
		Name:          driver.Name,
		VendorVersion: driver.Version,
	}, nil
}

// Probe reports driver health.
func (s *IdentityServer) Probe(
	ctx context.Context, req *csi.ProbeRequest) (*csi.ProbeResponse, error) {
	return &csi.ProbeResponse{
		Ready: &wrapperspb.BoolValue{Value: true},
	}, nil
}

// GetPluginCapabilities reports controller service availability.
func (s *IdentityServer) GetPluginCapabilities(
	ctx context.Context, req *csi.GetPluginCapabilitiesRequest) (*csi.GetPluginCapabilitiesResponse, error) {
	return &csi.GetPluginCapabilitiesResponse{
		Capabilities: []*csi.PluginCapability{
			{
				Type: &csi.PluginCapability_Service_{
					Service: &csi.PluginCapability_Service{
						Type: csi.PluginCapability_Service_CONTROLLER_SERVICE,
					},
				},
			},
		},
	}, nil
}
