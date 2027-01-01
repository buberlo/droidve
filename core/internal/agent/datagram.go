package agent

import (
	"net"
	"time"
)

// Each DNS request owns a connected upstream socket. Limit simultaneous
// requests, stop pending replies on shutdown, and never keep idle mappings.
func serveDNSForward(front *net.UDPConn, target *net.UDPAddr) {
	slots := make(chan struct{}, 64)
	var b [4096]byte
	for {
		n, client, err := front.ReadFromUDP(b[:])
		if err != nil {
			return
		}
		if n < 12 || !dnsClientAllowed(client.IP) || b[2]&0x80 != 0 {
			continue
		}
		select {
		case slots <- struct{}{}:
		default:
			continue
		}
		go func(packet []byte, peer *net.UDPAddr) {
			defer func() { <-slots }()
			back, err := net.DialUDP("udp4", nil, target)
			if err != nil {
				return
			}
			defer back.Close()
			_ = back.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err = back.Write(packet); err != nil {
				return
			}
			var reply [65535]byte
			n, err := back.Read(reply[:])
			if err == nil && n >= 12 && reply[0] == packet[0] && reply[1] == packet[1] && reply[2]&0x80 != 0 {
				_, _ = front.WriteToUDP(reply[:n], peer)
			}
		}(append([]byte(nil), b[:n]...), client)
	}
}

func dnsClientAllowed(ip net.IP) bool { return ip.IsPrivate() || ip.IsLoopback() }

func listenDNSPair(port int) (*net.UDPConn, *net.TCPListener, error) {
	udp, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil {
		return nil, nil, err
	}
	tcp, err := net.ListenTCP("tcp4", &net.TCPAddr{Port: udp.LocalAddr().(*net.UDPAddr).Port})
	if err != nil {
		udp.Close()
		return nil, nil, err
	}
	return udp, tcp, nil
}
