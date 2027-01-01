package runtime

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"strconv"
)

// Preserve unrelated XML, including comments and user-defined values.
func remapJellyfin(root *os.Root, oldPort, newPort int) error {
	const file = "rootfs/var/lib/jellyfin/config/network.xml"
	info, err := root.Lstat(file)
	if os.IsNotExist(err) {
		return nil // Created on first launch.
	}
	if err != nil {
		return err
	}
	invalid := fmt.Errorf("cannot safely remap custom Jellyfin network settings")
	if !info.Mode().IsRegular() || info.Size() > 1<<20 {
		return invalid
	}
	data, err := root.ReadFile(file)
	if err != nil {
		return err
	}
	d := xml.NewDecoder(bytes.NewReader(data))
	depth, roots, addresses := 0, 0, 0
	var start, end int64
	for {
		t, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return invalid
		}
		switch el := t.(type) {
		case xml.StartElement:
			if depth == 0 {
				roots++
				if el.Name.Local != "NetworkConfiguration" || roots != 1 {
					return invalid
				}
			}
			if depth == 1 {
				switch el.Name.Local {
				case "InternalHttpPort":
					if start != 0 {
						return invalid
					}
					start = d.InputOffset()
					var value string
					if d.DecodeElement(&value, &el) != nil || value != strconv.Itoa(oldPort) {
						return invalid
					}
					end = start + int64(len(value))
					if !bytes.Equal(data[start:d.InputOffset()], []byte(value+"</InternalHttpPort>")) {
						return invalid
					}
					continue
				case "LocalNetworkAddresses":
					var list struct {
						Values []string `xml:"string"`
						Other  []string `xml:",any"`
					}
					addresses++
					if d.DecodeElement(&list, &el) != nil || len(list.Other) != 0 || len(list.Values) != 1 || list.Values[0] != "127.0.0.1" {
						return invalid
					}
					continue
				}
			}
			depth++
		case xml.EndElement:
			depth--
		case xml.CharData:
			if depth == 0 && len(bytes.TrimSpace(el)) != 0 {
				return invalid
			}
		}
	}
	if addresses != 1 || start == 0 {
		return invalid
	}
	updated := append(data[:start:start], strconv.Itoa(newPort)...)
	return root.WriteFile(file, append(updated, data[end:]...), 0600)
}
