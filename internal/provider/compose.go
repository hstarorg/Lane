package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
)

type ComposeExecutor struct {
	workDir string
}

func NewComposeExecutor(workDir string) *ComposeExecutor {
	return &ComposeExecutor{workDir: workDir}
}

func (e *ComposeExecutor) projectDir(projectName string) string {
	return filepath.Join(e.workDir, projectName)
}

func (e *ComposeExecutor) RunStep(ctx context.Context, req ReleaseRequest, stepKey string, onLog func(string)) error {
	dir := e.projectDir(req.ProjectName)
	redact := MergeRedactSecrets(req.Secrets, req.Registries)
	logLine := func(s string) {
		if onLog != nil {
			onLog(RedactSecrets(s, redact))
		}
	}

	switch stepKey {
	case "preflight":
		logLine("[preflight] checking docker compose availability...")
		if err := e.runCmd(ctx, "", nil, redact, logLine, "docker", "compose", "version"); err != nil {
			return fmt.Errorf("docker compose unavailable: %w", err)
		}
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("create project dir: %w", err)
		}
		logLine("[preflight] workspace " + dir + " ready")
		return nil

	case "prepare":
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("create project dir: %w", err)
		}
		vars := mergedVars(req)
		rendered := RenderTemplateVars(req.ManifestYAML, vars)
		composePath := filepath.Join(dir, "compose.yaml")
		if err := os.WriteFile(composePath, []byte(rendered), 0o600); err != nil {
			return fmt.Errorf("write compose.yaml: %w", err)
		}
		envPath := filepath.Join(dir, ".env")
		if err := os.WriteFile(envPath, []byte(formatDotEnv(vars)), 0o600); err != nil {
			return fmt.Errorf("write .env: %w", err)
		}
		logLine(fmt.Sprintf("[prepare] rendered compose.yaml and .env (mode 0600, %d env vars, %d secrets masked)", len(req.EnvVars), len(req.Secrets)))
		return e.runCmd(ctx, dir, nil, redact, logLine, "docker", "compose", "-p", req.ProjectName, "config", "--quiet")

	case "pull":
		cfgDir, cleanup, err := PrepareTempDockerConfig(req.Registries)
		if err != nil {
			return fmt.Errorf("prepare docker registry config: %w", err)
		}
		defer cleanup()
		var extraEnv []string
		if cfgDir != "" {
			extraEnv = []string{"DOCKER_CONFIG=" + cfgDir}
			logLine(fmt.Sprintf("[pull] using %d configured registry credential(s)", len(req.Registries)))
		}
		logLine("[pull] pulling images for project " + req.ProjectName + "...")
		return e.runCmd(ctx, dir, extraEnv, redact, logLine, "docker", "compose", "-p", req.ProjectName, "pull")

	case "apply":
		cfgDir, cleanup, err := PrepareTempDockerConfig(req.Registries)
		if err != nil {
			return fmt.Errorf("prepare docker registry config: %w", err)
		}
		defer cleanup()
		var extraEnv []string
		if cfgDir != "" {
			extraEnv = []string{"DOCKER_CONFIG=" + cfgDir}
		}
		logLine("[apply] running docker compose up -d --remove-orphans...")
		return e.runCmd(ctx, dir, extraEnv, redact, logLine, "docker", "compose", "-p", req.ProjectName, "up", "-d", "--remove-orphans")

	case "verify":
		logLine("[verify] checking container status...")
		return e.runCmd(ctx, dir, nil, redact, logLine, "docker", "compose", "-p", req.ProjectName, "ps")

	default:
		return fmt.Errorf("unknown step %q", stepKey)
	}
}

func (e *ComposeExecutor) RunAction(ctx context.Context, req ActionRequest) error {
	dir := e.projectDir(req.ProjectName)
	var args []string
	switch req.Action {
	case ActionStart:
		args = []string{"compose", "-p", req.ProjectName, "start"}
	case ActionRestart:
		args = []string{"compose", "-p", req.ProjectName, "restart"}
	case ActionStop:
		args = []string{"compose", "-p", req.ProjectName, "stop"}
	case ActionDown:
		args = []string{"compose", "-p", req.ProjectName, "down", "--remove-orphans"}
	default:
		return fmt.Errorf("unsupported action %q", req.Action)
	}
	cmd := exec.CommandContext(ctx, "docker", args...)
	if _, err := os.Stat(dir); err == nil {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker %s: %s (%w)", req.Action, strings.TrimSpace(string(out)), err)
	}
	return nil
}

type composePSItem struct {
	Name       string `json:"Name"`
	Service    string `json:"Service"`
	Image      string `json:"Image"`
	State      string `json:"State"`
	Health     string `json:"Health"`
	Status     string `json:"Status"`
	Publishers []struct {
		URL           string `json:"URL"`
		TargetPort    int    `json:"TargetPort"`
		PublishedPort int    `json:"PublishedPort"`
		Protocol      string `json:"Protocol"`
	} `json:"Publishers"`
}

func (e *ComposeExecutor) InspectServices(ctx context.Context, req ActionRequest) ([]ServiceRuntime, error) {
	dir := e.projectDir(req.ProjectName)
	cmd := exec.CommandContext(ctx, "docker", "compose", "-p", req.ProjectName, "ps", "--all", "--format", "json")
	if _, err := os.Stat(dir); err == nil {
		cmd.Dir = dir
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		// No containers / compose project not created yet should return empty list cleanly.
		msg := strings.ToLower(string(out))
		if strings.Contains(msg, "no configuration file") || strings.Contains(msg, "no such") {
			return []ServiceRuntime{}, nil
		}
		return nil, fmt.Errorf("docker compose ps: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return ParseComposePSJSON(out)
}

// ParseComposePSJSON parses both JSON array (Compose <2.21) and NDJSON (Compose >=2.21 / v5) output.
func ParseComposePSJSON(raw []byte) ([]ServiceRuntime, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []ServiceRuntime{}, nil
	}

	var items []composePSItem
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return nil, fmt.Errorf("parse compose ps json array: %w", err)
		}
	} else {
		sc := bufio.NewScanner(bytes.NewReader(trimmed))
		sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for sc.Scan() {
			line := bytes.TrimSpace(sc.Bytes())
			if len(line) == 0 || line[0] != '{' {
				continue
			}
			var item composePSItem
			if err := json.Unmarshal(line, &item); err != nil {
				return nil, fmt.Errorf("parse compose ps ndjson line: %w", err)
			}
			items = append(items, item)
		}
	}

	out := make([]ServiceRuntime, 0, len(items))
	for _, item := range items {
		seenPorts := make(map[string]struct{})
		ports := make([]PortMapping, 0, len(item.Publishers))
		for _, p := range item.Publishers {
			if p.TargetPort <= 0 && p.PublishedPort <= 0 {
				continue
			}
			proto := p.Protocol
			if proto == "" {
				proto = "tcp"
			}
			key := fmt.Sprintf("%s:%d:%d/%s", p.URL, p.PublishedPort, p.TargetPort, proto)
			if _, dup := seenPorts[key]; dup {
				continue
			}
			seenPorts[key] = struct{}{}
			ports = append(ports, PortMapping{
				HostIP:        p.URL,
				PublishedPort: p.PublishedPort,
				TargetPort:    p.TargetPort,
				Protocol:      proto,
			})
		}
		sort.Slice(ports, func(i, j int) bool {
			if ports[i].PublishedPort != ports[j].PublishedPort {
				return ports[i].PublishedPort < ports[j].PublishedPort
			}
			if ports[i].TargetPort != ports[j].TargetPort {
				return ports[i].TargetPort < ports[j].TargetPort
			}
			if ports[i].HostIP != ports[j].HostIP {
				return ports[i].HostIP < ports[j].HostIP
			}
			return ports[i].Protocol < ports[j].Protocol
		})
		name := item.Service
		if name == "" {
			name = item.Name
		}
		out = append(out, ServiceRuntime{
			Name:          name,
			ContainerName: item.Name,
			Image:         item.Image,
			State:         strings.ToLower(item.State),
			Health:        strings.ToLower(item.Health),
			StatusText:    item.Status,
			Ports:         ports,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ContainerName < out[j].ContainerName
	})
	return out, nil
}

func (e *ComposeExecutor) StreamLogs(ctx context.Context, req LogRequest, onLine func(line string)) error {
	dir := e.projectDir(req.ProjectName)
	tail := req.Tail
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	args := []string{
		"compose", "-p", req.ProjectName, "logs",
		"--follow",
		"--tail", strconv.Itoa(tail),
		"--timestamps",
		"--no-color",
	}
	if svc := strings.TrimSpace(req.Service); svc != "" {
		args = append(args, svc)
	}
	err := e.runCmd(ctx, dirIfExists(dir), nil, req.Secrets, onLine, "docker", args...)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func dirIfExists(dir string) string {
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	return ""
}

func (e *ComposeExecutor) runCmd(ctx context.Context, dir string, extraEnv []string, secrets map[string]string, onLog func(string), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if len(extraEnv) > 0 {
		cmd.Env = append(os.Environ(), extraEnv...)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}

	var wg sync.WaitGroup
	stream := func(r io.Reader) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for sc.Scan() {
			onLog(RedactSecrets(sc.Text(), secrets))
		}
	}
	wg.Add(2)
	go stream(stdout)
	go stream(stderr)
	wg.Wait()
	return cmd.Wait()
}

func mergedVars(req ReleaseRequest) map[string]string {
	out := make(map[string]string, len(req.EnvVars)+len(req.Secrets)+3)
	for k, v := range req.EnvVars {
		out[k] = v
	}
	for k, v := range req.Secrets {
		out[k] = v
	}
	out["PROJECT_NAME"] = req.ProjectName
	out["RELEASE_ID"] = strconv.FormatInt(req.ReleaseID, 10)
	out["VERSION"] = req.Version
	return out
}

func formatDotEnv(vars map[string]string) string {
	keys := make([]string, 0, len(vars))
	for k := range vars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		v := strings.ReplaceAll(vars[k], "\n", `\n`)
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(v)
		b.WriteByte('\n')
	}
	return b.String()
}
