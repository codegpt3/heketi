package config

import "testing"

func TestValidate(t *testing.T) {
	c := &Config{Mode: ModeNode, Endpoint: "unix:///tmp/csi.sock", NodeID: "node1"}
	if err := c.Validate(); err != nil {
		t.Fatalf("node mode: %v", err)
	}
	c = &Config{Mode: ModeController, Endpoint: "unix:///tmp/csi.sock",
		HeketiURL: "http://heketi:8080", HeketiUser: "admin", HeketiKey: "k"}
	if err := c.Validate(); err != nil {
		t.Fatalf("controller mode: %v", err)
	}
	for _, bad := range []*Config{
		{Mode: "bogus"},
		{Mode: ModeController, Endpoint: "unix:///x"},
		{Mode: ModeController, Endpoint: "unix:///x", HeketiURL: "http://x"},
		{Mode: ModeNode, Endpoint: "unix:///x"},
	} {
		if err := bad.Validate(); err == nil {
			t.Fatalf("expected error for %+v", bad)
		}
	}
}

func TestParseEndpoint(t *testing.T) {
	p, a, err := ParseEndpoint("unix:///var/lib/csi/csi.sock")
	if err != nil || p != "unix" || a != "/var/lib/csi/csi.sock" {
		t.Fatalf("got %v %v %v", p, a, err)
	}
	if _, _, err := ParseEndpoint("tcp://127.0.0.1:1"); err == nil {
		t.Fatal("expected error for non-unix endpoint")
	}
	if _, _, err := ParseEndpoint("nosuchproto"); err == nil {
		t.Fatal("expected error for malformed endpoint")
	}
}
