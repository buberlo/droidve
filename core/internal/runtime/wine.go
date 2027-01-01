package runtime

import (
	"context"
	_ "embed"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

//go:embed launcher.sh
var desktopLauncher []byte

//go:embed wine.sh
var wineSetup []byte

func (a *PocketLinuxAdapter) stageWine(ctx context.Context, root string) error {
	dir := filepath.Join(root, "extras")
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	var sums string
	for _, p := range []struct{ name, arch, sha string }{
		{"wine64", "arm64", "b292ec1c66b4ec10f3038e712d00f30d251765986ffda6ba294ebb41467dde02"},
		{"libwine", "arm64", "91ad3178ec42932060a02b2735d40e4b7507704995e091aab2d96679178569f2"},
		{"fonts-wine", "all", "23ea26a992ed7b4577334441c14b2e4b0d95966fbcf87167adfb57f73b29d8d4"},
	} {
		url := "https://deb.debian.org/debian/pool/main/w/wine/" + p.name + "_10.0~repack-6_" + p.arch + ".deb"
		file, err := a.cfg.ImageFetcher(ctx, url, p.sha, "arm64")
		if err != nil {
			return err
		}
		dst := filepath.Join(dir, p.name+".deb")
		if err = copyWinePackage(file, dst); err != nil {
			return err
		}
		if actual, e := FileSHA256(dst); e != nil || actual != p.sha {
			return fmt.Errorf("Wine package digest mismatch")
		}
		sums += p.sha + "  " + p.name + ".deb\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "packages.sha256"), []byte(sums), 0600); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "run.sh"), wineSetup, 0600)
}
func copyWinePackage(src, dst string) error {
	in, e := os.Open(src)
	if e != nil {
		return e
	}
	defer in.Close()
	out, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = io.Copy(out, io.LimitReader(in, 80<<20))
	if err := out.Close(); err != nil {
		return err
	}
	return e
}
