package containers

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"
)

func fetchImage(ctx context.Context, ref, dest string) (string, int64, error) {
	if strings.HasPrefix(ref, "file://") {
		return importArchive(strings.TrimPrefix(ref, "file://"), dest)
	}
	if strings.HasPrefix(ref, "/") {
		return importArchive(ref, dest)
	}
	return pullRegistry(ctx, ref, dest)
}

func importArchive(path, dest string) (string, int64, error) {
	digest, err := fileDigest(path)
	if err != nil {
		return "", 0, err
	}
	r, err := openMaybeGzip(path)
	if err != nil {
		return "", 0, err
	}
	defer r.Close()
	size, err := unpackTar(r, dest)
	return "sha256:" + digest, size, err
}

func pullRegistry(ctx context.Context, ref, dest string) (string, int64, error) {
	host, repo, tag, err := splitReference(ref)
	if err != nil {
		return "", 0, err
	}
	client := &http.Client{Timeout: 10 * time.Minute}
	token, err := registryToken(ctx, client, host, repo)
	if err != nil {
		return "", 0, err
	}
	manifestURL := "https://" + host + "/v2/" + repo + "/manifests/" + tag
	body, media, err := registryGet(ctx, client, manifestURL, token, "application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.list.v2+json, application/vnd.oci.image.index.v1+json")
	if err != nil {
		return "", 0, err
	}
	if strings.Contains(media, "list") || strings.Contains(media, "index") {
		tag, err = pickPlatform(body)
		if err != nil {
			return "", 0, err
		}
		body, _, err = registryGet(ctx, client, "https://"+host+"/v2/"+repo+"/manifests/"+tag, token, "application/vnd.docker.distribution.manifest.v2+json, application/vnd.oci.image.manifest.v1+json")
		if err != nil {
			return "", 0, err
		}
	}
	sum := sha256.Sum256(body)
	var manifest struct {
		Layers []struct {
			Digest string `json:"digest"`
			Size   int64  `json:"size"`
		} `json:"layers"`
	}
	if err := json.Unmarshal(body, &manifest); err != nil {
		return "", 0, err
	}
	if len(manifest.Layers) == 0 {
		return "", 0, fmt.Errorf("image manifest has no layers")
	}
	var size int64
	for _, layer := range manifest.Layers {
		if layer.Size > 512<<20 {
			return "", 0, fmt.Errorf("layer exceeds 512 MiB")
		}
		blob, _, err := registryGet(ctx, client, "https://"+host+"/v2/"+repo+"/blobs/"+layer.Digest, token, "")
		if err != nil {
			return "", 0, err
		}
		n, err := unpackLayer(blob, dest)
		if err != nil {
			return "", 0, err
		}
		size += n
	}
	return "sha256:" + hex.EncodeToString(sum[:]), size, nil
}

func unpackLayer(blob []byte, dest string) (int64, error) {
	var r io.Reader = bytes.NewReader(blob)
	if len(blob) >= 2 && blob[0] == 0x1f && blob[1] == 0x8b {
		gz, err := gzip.NewReader(bytes.NewReader(blob))
		if err != nil {
			return 0, err
		}
		defer gz.Close()
		r = gz
	}
	return unpackTar(r, dest)
}

func splitReference(ref string) (host, repo, tag string, err error) {
	tag = "latest"
	if name, digest, ok := strings.Cut(ref, "@"); ok {
		ref = name
		tag = digest
	} else if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		tag = ref[i+1:]
		ref = ref[:i]
	}
	host = "registry-1.docker.io"
	repo = ref
	if first, rest, ok := strings.Cut(ref, "/"); ok && (strings.Contains(first, ".") || strings.Contains(first, ":") || first == "localhost") {
		host = first
		repo = rest
	} else if !strings.Contains(repo, "/") {
		repo = "library/" + repo
	}
	if host == "" || repo == "" || tag == "" || strings.Contains(repo, "..") {
		return "", "", "", fmt.Errorf("invalid image reference")
	}
	return host, repo, tag, nil
}

func registryToken(ctx context.Context, client *http.Client, host, repo string) (string, error) {
	auth := "https://auth.docker.io/token?service=registry.docker.io&scope=repository:" + repo + ":pull"
	if host == "ghcr.io" {
		auth = "https://ghcr.io/token?service=ghcr.io&scope=repository:" + repo + ":pull"
	} else if host != "registry-1.docker.io" {
		return "", nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, auth, nil)
	if err != nil {
		return "", err
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	var payload struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&payload); err != nil {
		return "", err
	}
	return payload.Token, nil
}

func registryGet(ctx context.Context, client *http.Client, rawURL, token, accept string) ([]byte, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("registry returned HTTP %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, 512<<20))
	return body, res.Header.Get("Content-Type"), err
}

func pickPlatform(body []byte) (string, error) {
	var index struct {
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform struct {
				Architecture string `json:"architecture"`
				OS           string `json:"os"`
			} `json:"platform"`
		} `json:"manifests"`
	}
	if err := json.Unmarshal(body, &index); err != nil {
		return "", err
	}
	want := runtime.GOARCH
	if want == "amd64" {
		want = "amd64"
	}
	for _, m := range index.Manifests {
		if m.Platform.OS == "linux" && (m.Platform.Architecture == want || (want == "arm64" && m.Platform.Architecture == "arm64")) {
			return m.Digest, nil
		}
	}
	return "", fmt.Errorf("no linux/%s manifest", runtime.GOARCH)
}
