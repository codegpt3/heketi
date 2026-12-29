// Package heketiclient wraps the repository go-client for the CSI
// driver, adding secret based construction helpers.
package heketiclient

import (
	"fmt"

	client "github.com/heketi/heketi/v10/client/api/go-client"
	"github.com/heketi/heketi/v10/pkg/glusterfs/api"
)

// Client is the interface the driver needs from heketi.
type Client interface {
	// VolumeCreate creates a volume per the given request.
	VolumeCreate(req *api.VolumeCreateRequest) (*api.VolumeInfoResponse, error)
	// VolumeInfo returns info for a volume by id.
	VolumeInfo(id string) (*api.VolumeInfoResponse, error)
	// VolumeExpand grows a volume by the given number of GiB.
	VolumeExpand(id string, addSize int) (*api.VolumeInfoResponse, error)
	// VolumeDelete deletes a volume by id.
	VolumeDelete(id string) error
	// VolumeList returns the ids of all volumes.
	VolumeList() (*api.VolumeListResponse, error)
}

// New builds a go-client based heketi client.
func New(url, user, key string) (Client, error) {
	if url == "" || user == "" {
		return nil, fmt.Errorf("heketi url and user are required")
	}
	c := client.NewClient(url, user, key)
	if c == nil {
		return nil, fmt.Errorf("unable to create heketi client")
	}
	return &goClient{c: c}, nil
}

// goClient adapts the repository client to the Client interface.
type goClient struct {
	c *client.Client
}

func (g *goClient) VolumeCreate(req *api.VolumeCreateRequest) (*api.VolumeInfoResponse, error) {
	return g.c.VolumeCreate(req)
}

func (g *goClient) VolumeInfo(id string) (*api.VolumeInfoResponse, error) {
	return g.c.VolumeInfo(id)
}

func (g *goClient) VolumeExpand(id string, addSize int) (*api.VolumeInfoResponse, error) {
	req := &api.VolumeExpandRequest{Size: addSize}
	return g.c.VolumeExpand(id, req)
}

func (g *goClient) VolumeDelete(id string) error {
	return g.c.VolumeDelete(id)
}

func (g *goClient) VolumeList() (*api.VolumeListResponse, error) {
	return g.c.VolumeList()
}
