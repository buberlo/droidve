package containers

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
)

// ServeModule exposes a Backend on a Unix socket for a separate engine process.
// The foreign engine stays outside the DroidVE binary.
func ServeModule(socket string, backend Backend) (net.Listener, error) {
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		return nil, err
	}
	_ = os.Remove(socket)
	ln, err := net.Listen("unix", socket)
	if err != nil {
		return nil, err
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveModuleConn(conn, backend)
		}
	}()
	return ln, nil
}

func serveModuleConn(conn net.Conn, backend Backend) {
	defer conn.Close()
	var req moduleRequest
	if err := json.NewDecoder(bufio.NewReader(conn)).Decode(&req); err != nil {
		return
	}
	resp := moduleResponse{}
	if req.Protocol != "" && req.Protocol != moduleProtocol {
		resp.Error = "unsupported module protocol"
		_ = json.NewEncoder(conn).Encode(resp)
		return
	}
	result, err := dispatchModule(backend, req)
	if err != nil {
		resp.Error = err.Error()
	} else if result != nil {
		raw, merr := json.Marshal(result)
		if merr != nil {
			resp.Error = merr.Error()
		} else {
			resp.Result = raw
		}
	}
	_ = json.NewEncoder(conn).Encode(resp)
}

func dispatchModule(backend Backend, req moduleRequest) (any, error) {
	ctx := context.Background()
	switch req.Method {
	case "info":
		return backend.Info(), nil
	case "pull":
		var p PullRequest
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		return backend.Pull(ctx, p)
	case "images":
		return backend.Images()
	case "run":
		var p RunRequest
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		return backend.Run(ctx, p)
	case "list":
		return backend.List()
	case "start":
		var p IDRequest
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		return backend.Start(ctx, p.ID)
	case "stop":
		var p IDRequest
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		return backend.Stop(ctx, p.ID)
	case "remove":
		var p IDRequest
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		return map[string]bool{"ok": true}, backend.Remove(ctx, p.ID)
	case "logs":
		var p LogsRequest
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		logs, err := backend.Logs(p.ID, p.Tail)
		return map[string]string{"logs": logs}, err
	case "volumes":
		return backend.Volumes()
	case "create_volume":
		var p VolumeRequest
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, err
		}
		return backend.CreateVolume(p.Name)
	default:
		return nil, errUnknownMethod(req.Method)
	}
}

type methodError string

func (e methodError) Error() string { return "unknown module method: " + string(e) }
func errUnknownMethod(method string) error { return methodError(method) }
