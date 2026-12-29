// heketi-csi-driver is the thin CSI driver for heketi managed
// GlusterFS clusters. Controller requests are forwarded to the heketi
// REST API; node requests mount volumes via the glusterfs FUSE client.
package main

import (
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/grpc"

	"github.com/heketi/heketi/v10/csi/pkg/config"
	"github.com/heketi/heketi/v10/csi/pkg/controller"
	"github.com/heketi/heketi/v10/csi/pkg/driver"
	"github.com/heketi/heketi/v10/csi/pkg/node"
)

func main() {
	cfg := config.FromFlags()
	if err := cfg.Validate(); err != nil {
		log.Fatalf("CONFIG: %v", err)
	}

	proto, addr, err := config.ParseEndpoint(cfg.Endpoint)
	if err != nil {
		log.Fatalf("CONFIG: %v", err)
	}
	if err := os.Remove(addr); err != nil && !os.IsNotExist(err) {
		log.Fatalf("unable to prepare socket %v: %v", addr, err)
	}

	listener, err := net.Listen(proto, addr)
	if err != nil {
		log.Fatalf("unable to listen on %v: %v", cfg.Endpoint, err)
	}

	server := grpc.NewServer()

	controller.RegisterIdentityServer(server, controller.NewIdentityServer())

	switch cfg.Mode {
	case config.ModeController, config.ModeAll:
		ctrl, err := controller.NewControllerServer(cfg)
		if err != nil {
			log.Fatalf("CONTROLLER: %v", err)
		}
		controller.RegisterControllerServer(server, ctrl)
		log.Printf("controller service enabled (heketi: %v)", cfg.HeketiURL)
	}
	switch cfg.Mode {
	case config.ModeNode, config.ModeAll:
		nodeServer, err := node.NewNodeServer(cfg.NodeID, "")
		if err != nil {
			log.Fatalf("NODE: %v", err)
		}
		node.RegisterNodeServer(server, nodeServer)
		log.Printf("node service enabled (node id: %v)", cfg.NodeID)
	}

	log.Printf("heketi-csi-driver %v (%v) listening on %v",
		driver.Version, driver.Name, cfg.Endpoint)
	go func() {
		if err := server.Serve(listener); err != nil {
			log.Fatalf("grpc serve: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Printf("shutting down")
	server.GracefulStop()
	_ = listener.Close()
	fmt.Println("stopped")
}
