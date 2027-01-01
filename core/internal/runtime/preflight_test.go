package runtime

import (
	"github.com/buberlo/droidve/internal/protocol"
	"net"
	"testing"
)

func TestServicePreflight(t *testing.T) {
	ln, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	spec := protocol.InstanceSpec{Appliance: "redis", Ports: []protocol.PortMapping{{Guest: ln.Addr().(*net.TCPAddr).Port}}}
	if servicePreflight(spec, nil, 3000) == nil {
		t.Fatal("busy port")
	}
	spec.Ports[0].Guest = 15555
	if servicePreflight(spec, nil, 64) == nil {
		t.Fatal("disk reserve")
	}
	if servicePreflight(spec, []protocol.InstanceInfo{{Name: "existing", Ports: spec.Ports}}, 3000) == nil {
		t.Fatal("reserved port")
	}
}

func TestCataloguePreflightEstimates(t *testing.T) {
	for name, pkg := range protocol.ServicePackages {
		t.Run(name, func(t *testing.T) {
			req := pkg.Manifest().Requirements
			if req.InstallFreeMiB < 1024 || req.DownloadBytes != pkg.Download {
				t.Fatal("invalid preview", req)
			}
			spec := protocol.InstanceSpec{Appliance: name}
			if servicePreflight(spec, nil, int(req.InstallFreeMiB)-1) == nil {
				t.Fatal("accepted below preview threshold")
			}
			if err := servicePreflight(spec, nil, int(req.InstallFreeMiB)); err != nil {
				t.Fatal("rejected at preview threshold", err)
			}
		})
	}
}
