package runtime

import (
	"encoding/binary"
	"io"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"
)

// Run against an isolated DNS guest with allowed.droidve.test mapped to
// 192.0.2.42 and blocked.droidve.test on its denylist (null response).
// An unset port skips the device drill, so regular unit tests never use DNS.
func TestLocalDNSService(t *testing.T) {
	raw := os.Getenv("DVE_TEST_DNS_PORT")
	if raw == "" {
		t.Skip("requires a configured DNS test guest")
	}
	port, err := strconv.Atoi(raw)
	if err != nil || port < 1024 || port > 65535 {
		t.Fatal("invalid DNS fixture port")
	}
	for _, network := range []string{"udp4", "tcp4"} {
		for _, tc := range []struct {
			name string
			want [4]byte
		}{
			{"allowed.droidve.test.", [4]byte{192, 0, 2, 42}},
			{"blocked.droidve.test.", [4]byte{}},
		} {
			t.Run(network+"/"+tc.name, func(t *testing.T) {
				c, e := net.DialTimeout(network, net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 3*time.Second)
				if e != nil {
					t.Fatal(e)
				}
				defer c.Close()
				if e = c.SetDeadline(time.Now().Add(5 * time.Second)); e != nil {
					t.Fatal(e)
				}
				q := dnsmessage.Question{Name: dnsmessage.MustNewName(tc.name), Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}
				msg := dnsmessage.Message{Header: dnsmessage.Header{ID: 0xd0aa, RecursionDesired: true}, Questions: []dnsmessage.Question{q}}
				packet, e := msg.Pack()
				if e != nil {
					t.Fatal(e)
				}
				if network == "tcp4" {
					packet = append(binary.BigEndian.AppendUint16(nil, uint16(len(packet))), packet...)
				}
				if n, e := c.Write(packet); e != nil || n != len(packet) {
					t.Fatalf("write %d of %d: %v", n, len(packet), e)
				}
				var data []byte
				if network == "tcp4" {
					var length uint16
					if e = binary.Read(c, binary.BigEndian, &length); e != nil {
						t.Fatal(e)
					}
					data = make([]byte, length)
					if _, e = io.ReadFull(c, data); e != nil {
						t.Fatal(e)
					}
				} else {
					data = make([]byte, 65535)
					n, e := c.Read(data)
					if e != nil {
						t.Fatal(e)
					}
					data = data[:n]
				}
				var response dnsmessage.Message
				if e = response.Unpack(data); e != nil {
					t.Fatal(e)
				}
				if !response.Response || response.Truncated || response.ID != msg.ID || response.OpCode != 0 || response.RCode != dnsmessage.RCodeSuccess || len(response.Questions) != 1 || response.Questions[0] != q || len(response.Answers) != 1 {
					t.Fatalf("unexpected DNS response: code %v, %d answers", response.RCode, len(response.Answers))
				}
				a := response.Answers[0]
				ip, ok := a.Body.(*dnsmessage.AResource)
				if !ok || a.Header.Name != q.Name || a.Header.Class != q.Class {
					t.Fatalf("unexpected answer header %v", a.Header)
				}
				if ip.A != tc.want {
					t.Fatalf("%s returned %s, expected %s", tc.name, net.IP(ip.A[:]), net.IP(tc.want[:]))
				}
				t.Log(network, tc.name, net.IP(ip.A[:]))
			})
		}
	}
}
