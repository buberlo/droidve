package containers

import (
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

type composeFile struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Image       string            `yaml:"image"`
	Command     any               `yaml:"command"`
	Environment any               `yaml:"environment"`
	Ports       []string          `yaml:"ports"`
	Volumes     []string          `yaml:"volumes"`
	Container   string            `yaml:"container_name"`
	Build       any               `yaml:"build"`
}

func parseCompose(raw string) ([]RunRequest, error) {
	var file composeFile
	if err := yaml.Unmarshal([]byte(raw), &file); err != nil {
		return nil, fmt.Errorf("invalid compose file: %w", err)
	}
	if len(file.Services) == 0 {
		return nil, fmt.Errorf("compose file has no services")
	}
	var out []RunRequest
	for name, svc := range file.Services {
		if svc.Build != nil {
			return nil, fmt.Errorf("compose build is not supported")
		}
		if strings.TrimSpace(svc.Image) == "" {
			return nil, fmt.Errorf("service %s has no image", name)
		}
		run := RunRequest{Name: name, Image: svc.Image, Command: composeCommand(svc.Command), Env: composeEnv(svc.Environment)}
		if svc.Container != "" {
			run.Name = svc.Container
		}
		for _, p := range svc.Ports {
			mapped, err := parsePort(p)
			if err != nil {
				return nil, err
			}
			run.Ports = append(run.Ports, mapped)
		}
		for _, v := range svc.Volumes {
			name, target, ok := strings.Cut(v, ":")
			if !ok || name == "" || target == "" {
				return nil, fmt.Errorf("volume %s must be name:target", v)
			}
			run.Volumes = append(run.Volumes, VolumeMount{Name: name, Target: target})
		}
		out = append(out, run)
	}
	return out, nil
}

func composeCommand(v any) []string {
	switch c := v.(type) {
	case string:
		if c == "" {
			return nil
		}
		return strings.Fields(c)
	case []any:
		var out []string
		for _, item := range c {
			out = append(out, fmt.Sprint(item))
		}
		return out
	default:
		return nil
	}
}

func composeEnv(v any) map[string]string {
	out := map[string]string{}
	switch e := v.(type) {
	case map[string]any:
		for k, val := range e {
			out[k] = fmt.Sprint(val)
		}
	case []any:
		for _, item := range e {
			k, val, ok := strings.Cut(fmt.Sprint(item), "=")
			if ok {
				out[k] = val
			}
		}
	}
	return out
}

func parsePort(raw string) (PortMap, error) {
	proto := "tcp"
	if host, rest, ok := strings.Cut(raw, "/"); ok {
		raw = host
		proto = rest
	}
	parts := strings.Split(raw, ":")
	if len(parts) == 1 {
		guest, err := strconv.Atoi(parts[0])
		if err != nil {
			return PortMap{}, fmt.Errorf("invalid port %s", raw)
		}
		return PortMap{Host: guest, Guest: guest, Protocol: proto}, nil
	}
	host, err1 := strconv.Atoi(parts[len(parts)-2])
	guest, err2 := strconv.Atoi(parts[len(parts)-1])
	if err1 != nil || err2 != nil {
		return PortMap{}, fmt.Errorf("invalid port %s", raw)
	}
	return PortMap{Host: host, Guest: guest, Protocol: proto}, nil
}
