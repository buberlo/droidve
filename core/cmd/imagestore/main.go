// Offline signing tool. Keep the private seed on the signing workstation.
package main

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"github.com/buberlo/droidve/internal/imagestore"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func main() {
	home, err := os.UserHomeDir()
	must(err)
	key := flag.String("key", filepath.Join(home, ".config", "droidve", "store.seed"), "private signing seed")
	initKey := flag.Bool("init", false, "create a new signing key, refusing to replace an existing one")
	flag.Parse()
	if *initKey {
		must(os.MkdirAll(filepath.Dir(*key), 0700))
		pub, priv, err := ed25519.GenerateKey(nil)
		must(err)
		f, err := os.OpenFile(*key, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		must(err)
		_, err = f.Write(priv.Seed())
		must(err)
		must(f.Close())
		fmt.Println(hex.EncodeToString(pub))
		return
	}
	st, err := os.Lstat(*key)
	must(err)
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() != ed25519.SeedSize {
		log.Fatal("expected a private, mode 0600 Ed25519 seed file")
	}
	seed, err := os.ReadFile(*key)
	must(err)
	if len(seed) != ed25519.SeedSize {
		log.Fatal("invalid seed")
	}
	priv := ed25519.NewKeyFromSeed(seed)
	var images []imagestore.Image
	for _, arg := range flag.Args() {
		label, path, ok := strings.Cut(arg, "=")
		kind, name, has := strings.Cut(label, "/")
		if !ok || !has {
			log.Fatal("expected Kind/name=path")
		}
		image, err := imagestore.Sign(priv, kind, name, path)
		must(err)
		images = append(images, image)
	}
	sort.Slice(images, func(i, j int) bool { return images[i].Kind+"/"+images[i].Name < images[j].Kind+"/"+images[j].Name })
	data, err := json.MarshalIndent(images, "", "  ")
	must(err)
	_, err = imagestore.Parse(data, priv.Public().(ed25519.PublicKey))
	must(err)
	fmt.Println(string(data))
}
func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
