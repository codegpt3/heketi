// Package config holds the runtime configuration for the heketi CSI
// driver, sourced from command line flags and environment variables.
package config

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// Mode selects which CSI services a driver process provides.
type Mode string

const (
	// ModeController runs identity + controller services.
	ModeController Mode = "controller"
	// ModeNode runs identity + node services.
	ModeNode Mode = "node"
	// ModeAll runs all services in one process (mainly for testing).
	ModeAll Mode = "all"
)

// Config is the resolved runtime configuration.
type Config struct {
	// Mode selects the services to run.
	Mode Mode
	// Endpoint is the CSI socket path (e.g. unix:///tmp/csi.sock).
	Endpoint string
	// NodeID is the kubernetes node name for node mode.
	NodeID string
	// HeketiURL is the base URL of the heketi server.
	HeketiURL string
	// HeketiUser is the heketi API user (typically "admin").
	HeketiUser string
	// HeketiKey is the heketi API key for HeketiUser.
	HeketiKey string
}

// Validate checks that the configuration is usable.
func (c *Config) Validate() error {
	switch c.Mode {
	case ModeController, ModeNode, ModeAll:
	default:
		return fmt.Errorf("invalid mode %q: must be controller, node or all", c.Mode)
	}
	if c.Endpoint == "" {
		return fmt.Errorf("--endpoint is required")
	}
	if c.Mode == ModeNode && c.NodeID == "" {
		return fmt.Errorf("--node-id is required in node mode")
	}
	if c.Mode == ModeController || c.Mode == ModeAll {
		if c.HeketiURL == "" {
			return fmt.Errorf("--heketi-url is required in controller mode")
		}
		if c.HeketiUser == "" || c.HeketiKey == "" {
			return fmt.Errorf("--heketi-user and --heketi-key are required in controller mode")
		}
	}
	return nil
}

// FromFlags builds a Config from command line flags. Flags are
// registered on the default flag set; call flag.Parse() before using
// the returned configuration.
func FromFlags() *Config {
	c := &Config{}
	flag.StringVar(&c.Endpoint, "endpoint", "",
		"CSI socket endpoint, e.g. unix:///var/lib/csi/csi.sock")
	var mode string
	flag.StringVar(&mode, "mode", string(ModeAll),
		"services to run: controller, node or all")
	flag.StringVar(&c.NodeID, "node-id", "", "id (name) of this kubernetes node")
	flag.StringVar(&c.HeketiURL, "heketi-url", "",
		"base URL of the heketi server, e.g. http://heketi:8080")
	flag.StringVar(&c.HeketiUser, "heketi-user", "admin", "heketi API user")
	key := flag.String("heketi-key", "", "heketi API key (may also be set via HEKETI_CSI_KEY)")
	flag.Parse()
	c.Mode = Mode(mode)
	if *key == "" {
		*key = os.Getenv("HEKETI_CSI_KEY")
	}
	c.HeketiKey = strings.TrimSpace(*key)
	return c
}

// ParseEndpoint splits a CSI endpoint into protocol and address.
func ParseEndpoint(endpoint string) (proto, addr string, err error) {
	parts := strings.SplitN(endpoint, "://", 2)
	if len(parts) != 2 {
		return "", "", fmt.Errorf("endpoint %q must be in proto://addr form", endpoint)
	}
	if parts[0] != "unix" {
		return "", "", fmt.Errorf("unsupported endpoint protocol %q: only unix sockets are supported", parts[0])
	}
	return parts[0], parts[1], nil
}
