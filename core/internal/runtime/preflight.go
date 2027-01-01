package runtime

import (
	"fmt"
	"net"
	"strconv"

	"github.com/buberlo/droidve/internal/protocol"
)

// Check both inactive reservations and actual listeners before provisioning.
// Binding is a preflight only. The service must still report later failures.
func servicePreflight(spec protocol.InstanceSpec, existing []protocol.InstanceInfo, free int) error {
	p, managed := protocol.ServicePackages[spec.Appliance]
	if !managed {
		return nil
	}
	need := p.InstallFreeMiB()
	if free > 0 && int64(free) < need {
		return fmt.Errorf("%s requires an estimated %d MiB free including reserve, %d MiB available", p.Title, need, free)
	}
	used := map[int]string{}
	for _, g := range existing {
		for _, m := range g.Ports {
			used[m.Guest] = g.Name
			if m.LAN > 0 {
				used[m.LAN] = g.Name
			}
		}
	}
	for _, m := range spec.Ports {
		for _, port := range []int{m.Guest, m.LAN} {
			if port == 0 {
				continue
			}
			if name, ok := used[port]; ok {
				return fmt.Errorf("port %d is assigned to %s", port, name)
			}
			host := "127.0.0.1"
			if port == m.LAN {
				host = "0.0.0.0"
			}
			addr := net.JoinHostPort(host, strconv.Itoa(port))
			if m.Protocol == "udp" {
				c, e := net.ListenPacket("udp4", addr)
				if e != nil {
					return fmt.Errorf("UDP port %d is unavailable", port)
				}
				c.Close()
			} else {
				c, e := net.Listen("tcp4", addr)
				if e != nil {
					return fmt.Errorf("TCP port %d is unavailable", port)
				}
				c.Close()
			}
		}
	}
	return nil
}
