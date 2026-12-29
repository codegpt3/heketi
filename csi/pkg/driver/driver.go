// Package driver holds values and helpers shared by all driver
// services.
package driver

import (
	"google.golang.org/grpc"
)

const (
	// Name is the CSI driver name registered with kubernetes.
	Name = "csi.heketi.gluster.org"
	// Version is reported via the identity service.
	Version = "0.1.0"
)

// Registrar is implemented by grpc.Server; services register
// themselves through it.
type Registrar interface {
	grpc.ServiceRegistrar
}
