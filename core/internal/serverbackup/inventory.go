package serverbackup

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/buberlo/droidve/internal/protocol"
)

// GuestRecord identifies a saved configuration without copying environment
// variables, commands, download URLs or credentials into the catalogue.
type GuestRecord struct {
	Appliance        string `json:",omitempty"`
	Adapter          string `json:",omitempty"`
	ConfigSHA256     string
	ImageSHA256      string `json:",omitempty"`
	CatalogueVersion string `json:",omitempty"`
	PostgresID       string `json:",omitempty"`
	RedisID          string `json:",omitempty"`
	ModelID          string `json:",omitempty"`
}

func guestDirectory(name string) string {
	suffix, ok := strings.CutPrefix(name, "files/agent/instances/")
	id, rest, found := strings.Cut(suffix, "/")
	if !ok || !found || rest != "config.json" {
		return ""
	}
	return id
}

func describeGuest(raw []byte, spec protocol.InstanceSpec) GuestRecord {
	r := GuestRecord{Appliance: spec.Appliance, Adapter: spec.Adapter, ConfigSHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), PostgresID: spec.PostgresID, RedisID: spec.RedisID, ModelID: spec.ModelID}
	if b, err := hex.DecodeString(spec.RootfsSHA256); err == nil && len(b) == sha256.Size {
		r.ImageSHA256 = strings.ToLower(spec.RootfsSHA256)
		if pkg, ok := protocol.ServicePackages[spec.Appliance]; ok && strings.EqualFold(pkg.SHA256, r.ImageSHA256) {
			r.CatalogueVersion = pkg.Version
		}
	}
	return r
}

func (inv Inventory) checkGuest(id string, raw []byte, spec protocol.InstanceSpec) error {
	if inv.Guests == nil {
		return nil
	} // Earlier DVE-HOST-1 archives.
	saved, ok := inv.Guests[id]
	actual := describeGuest(raw, spec)
	// The receiving catalogue may have changed since export.
	actual.CatalogueVersion = saved.CatalogueVersion
	if !ok || actual != saved {
		return fmt.Errorf("guest inventory mismatch")
	}
	return nil
}

// Keep only validated numbers in memory. The preview receives field names,
// never environment values. Recompute from restored configs even if a manifest
// supplied its own diagnostics.
type guestPorts struct{ exposed, pg, redis, model int }

func savedPorts(s protocol.InstanceSpec) guestPorts {
	number := func(key string) int {
		value := s.Env[key]
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 65535 || strconv.Itoa(n) != value {
			return 0
		}
		return n
	}
	p := guestPorts{pg: number("DVE_PG_PORT"), redis: number("DVE_REDIS_PORT"), model: number("DVE_MODEL_PORT")}
	if len(s.Ports) == 1 {
		p.exposed = s.Ports[0].Guest
	}
	return p
}

func checkPorts(guests map[string]GuestRecord, ports map[string]guestPorts) map[string][]string {
	var issues map[string][]string
	for id, g := range guests {
		p := ports[id]
		check := func(field, target, kind string, want int) {
			if target == "" || guests[target].Appliance != kind {
				return
			}
			if want == 0 || ports[target].exposed != want {
				if issues == nil {
					issues = make(map[string][]string)
				}
				issues[id] = append(issues[id], field)
			}
		}
		switch g.Appliance {
		case "immich":
			check("PostgresID", g.PostgresID, "postgresql", p.pg)
			check("RedisID", g.RedisID, "redis", p.redis)
		case "open-webui":
			check("ModelID", g.ModelID, "llama-cpp", p.model)
		}
	}
	return issues
}
