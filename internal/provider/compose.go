package provider

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	composeVerifyTimeout          = 90 * time.Second
	composeVerifyPollInterval     = 2 * time.Second
	composeVerifyMaxEmptyPolls    = 3
	composeVerifyMaxRestartChecks = 5
)

type ComposeExecutor struct {
	workDir string
}

func NewComposeExecutor(workDir string) *ComposeExecutor {
	if abs, err := filepath.Abs(workDir); err == nil {
		workDir = abs
	}
	return &ComposeExecutor{workDir: workDir}
}

func (e *ComposeExecutor) projectDir(projectName string) string {
	return filepath.Join(e.workDir, projectName)
}

func (e *ComposeExecutor) RunStep(ctx context.Context, req ReleaseRequest, stepKey string, onLog func(string)) error {
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return err
	}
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
		cleanedFiles, err := validateProjectFiles(req.Files)
		if err != nil {
			return err
		}
		vars := mergedVars(req)
		rendered := RenderTemplateVars(req.ManifestYAML, vars)
		tmpCompose, err := writeTempFile(dir, ".compose-*.yaml", []byte(rendered))
		if err != nil {
			return fmt.Errorf("stage compose.yaml: %w", err)
		}
		defer func() { _ = os.Remove(tmpCompose) }()

		tmpEnv, err := writeTempFile(dir, ".env-*", []byte(formatDotEnv(vars)))
		if err != nil {
			return fmt.Errorf("stage .env: %w", err)
		}
		defer func() { _ = os.Remove(tmpEnv) }()

		logLine(fmt.Sprintf("[prepare] validating compose.yaml and .env (%d env vars, %d secrets masked)...", len(req.EnvVars), len(req.Secrets)))
		if err := e.runCmd(ctx, dir, nil, redact, logLine, "docker", "compose", "-p", req.ProjectName, "--env-file", filepath.Base(tmpEnv), "-f", filepath.Base(tmpCompose), "config", "--quiet"); err != nil {
			return err
		}
		if err := os.Rename(tmpCompose, filepath.Join(dir, "compose.yaml")); err != nil {
			return fmt.Errorf("commit compose.yaml: %w", err)
		}
		if err := os.Rename(tmpEnv, filepath.Join(dir, ".env")); err != nil {
			return fmt.Errorf("commit .env: %w", err)
		}
		if err := writeProjectFiles(dir, cleanedFiles); err != nil {
			return err
		}
		if len(cleanedFiles) > 0 {
			logLine(fmt.Sprintf("[prepare] wrote compose.yaml, .env, and %d extra file(s) (mode 0600)", len(cleanedFiles)))
		} else {
			logLine("[prepare] wrote compose.yaml and .env (mode 0600)")
		}
		return nil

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
		return e.verifyReadiness(ctx, dir, req, redact, logLine)

	default:
		return fmt.Errorf("unknown step %q", stepKey)
	}
}

func (e *ComposeExecutor) RunAction(ctx context.Context, req ActionRequest) error {
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return err
	}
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
	cmd := newChildCommand(ctx, "docker", args...)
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
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return nil, err
	}
	dir := e.projectDir(req.ProjectName)
	cmd := newChildCommand(ctx, "docker", "compose", "-p", req.ProjectName, "ps", "--all", "--format", "json")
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
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return err
	}
	if err := ValidateLogService(req.Service); err != nil {
		return err
	}
	if err := ValidateLogSince(req.Since); err != nil {
		return err
	}
	dir := e.projectDir(req.ProjectName)
	args := buildComposeLogArgs(req)
	err := e.runCmd(ctx, dirIfExists(dir), nil, req.Secrets, onLine, "docker", args...)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func (e *ComposeExecutor) OpenExec(ctx context.Context, req ExecRequest) (ExecSession, error) {
	valid, err := ValidateExecRequest(req)
	if err != nil {
		return nil, err
	}
	dir := e.projectDir(valid.ProjectName)
	args := []string{"compose", "-p", valid.ProjectName, "exec", "-e", "TERM=xterm-256color", "--", valid.Service}
	args = append(args, execShellArgs(valid.Shell)...)
	return startPTYSession(ctx, dirIfExists(dir), nil, valid.Cols, valid.Rows, "docker", args...)
}

func buildComposeLogArgs(req LogRequest) []string {
	tail := req.Tail
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	args := []string{
		"compose", "-p", req.ProjectName, "logs",
		"--tail", strconv.Itoa(tail),
		"--timestamps",
		"--no-color",
	}
	if req.ShouldFollow() {
		args = append(args, "--follow")
	}
	if since := strings.TrimSpace(req.Since); since != "" {
		args = append(args, "--since", since)
	}
	if svc := strings.TrimSpace(req.Service); svc != "" {
		args = append(args, "--", svc)
	}
	return args
}

func dirIfExists(dir string) string {
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	return ""
}

func (e *ComposeExecutor) runCmd(ctx context.Context, dir string, extraEnv []string, secrets map[string]string, onLog func(string), name string, args ...string) error {
	env := make([]string, 0, len(extraEnv)+1)
	env = append(env, "COMPOSE_ANSI=never")
	env = append(env, extraEnv...)
	return runStreamingCmd(ctx, dir, env, "", secrets, onLog, name, args...)
}

func (e *ComposeExecutor) verifyReadiness(ctx context.Context, dir string, req ReleaseRequest, redact map[string]string, logLine func(string)) error {
	logLine("[verify] waiting for all project services to become ready...")
	deadline := time.Now().Add(composeVerifyTimeout)
	emptyPolls := 0
	restartCounts := make(map[string]int)
	lastPendingMsg := ""

	for {
		services, err := e.InspectServices(ctx, ActionRequest{
			ProjectName: req.ProjectName,
			TargetType:  req.TargetType,
		})
		if err != nil {
			return fmt.Errorf("inspect compose containers: %w", err)
		}
		if len(services) == 0 {
			emptyPolls++
			if emptyPolls >= composeVerifyMaxEmptyPolls {
				return errors.New("no containers found for project after apply")
			}
		} else {
			emptyPolls = 0
			ready, failed, pending := evaluateComposeReadiness(services)

			// Escalate containers stuck in a restart loop so users don't wait the full timeout.
			var stillPending []ServiceRuntime
			for _, svc := range pending {
				if svc.State == "restarting" {
					restartCounts[svc.ContainerName]++
					if restartCounts[svc.ContainerName] >= composeVerifyMaxRestartChecks {
						failed = append(failed, svc)
						continue
					}
				} else {
					delete(restartCounts, svc.ContainerName)
				}
				stillPending = append(stillPending, svc)
			}
			pending = stillPending

			if len(failed) > 0 {
				reasons := make([]string, 0, len(failed))
				for _, svc := range failed {
					reasons = append(reasons, formatServiceStatus(svc))
					e.dumpFailureLogs(ctx, dir, req.ProjectName, svc.Name, redact, logLine)
				}
				return fmt.Errorf("service readiness failed: %s", strings.Join(reasons, "; "))
			}
			if ready && len(pending) == 0 {
				for _, svc := range services {
					logLine("[verify] ready: " + formatServiceStatus(svc))
				}
				return nil
			}
			parts := make([]string, 0, len(pending))
			for _, svc := range pending {
				parts = append(parts, formatServiceStatus(svc))
			}
			msg := "[verify] waiting: " + strings.Join(parts, ", ")
			if msg != lastPendingMsg {
				logLine(msg)
				lastPendingMsg = msg
			}
		}

		if time.Now().After(deadline) {
			services, _ := e.InspectServices(ctx, ActionRequest{ProjectName: req.ProjectName, TargetType: req.TargetType})
			_, failed, pending := evaluateComposeReadiness(services)
			problem := append(failed, pending...)
			reasons := make([]string, 0, len(problem))
			for _, svc := range problem {
				reasons = append(reasons, formatServiceStatus(svc))
				e.dumpFailureLogs(ctx, dir, req.ProjectName, svc.Name, redact, logLine)
			}
			if len(reasons) == 0 {
				return errors.New("timed out waiting for project containers to start")
			}
			return fmt.Errorf("timed out waiting for services to become ready: %s", strings.Join(reasons, "; "))
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(composeVerifyPollInterval):
		}
	}
}

func (e *ComposeExecutor) dumpFailureLogs(ctx context.Context, dir, projectName, serviceName string, redact map[string]string, logLine func(string)) {
	logLine(fmt.Sprintf("[verify] tail logs for %s:", serviceName))
	logCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	args := []string{"compose", "-p", projectName, "logs", "--tail", "40", "--no-color"}
	if svc := strings.TrimSpace(serviceName); svc != "" && ValidateLogService(svc) == nil {
		args = append(args, "--", svc)
	}
	_ = e.runCmd(logCtx, dirIfExists(dir), nil, redact, logLine, "docker", args...)
}

func evaluateComposeReadiness(services []ServiceRuntime) (ready bool, failed []ServiceRuntime, pending []ServiceRuntime) {
	if len(services) == 0 {
		return false, nil, nil
	}
	for _, svc := range services {
		state := strings.ToLower(strings.TrimSpace(svc.State))
		health := strings.ToLower(strings.TrimSpace(svc.Health))

		if health == "unhealthy" || state == "dead" {
			failed = append(failed, svc)
			continue
		}
		if state == "exited" {
			// Allow one-shot init/migration containers that exited cleanly with status 0.
			if isCleanZeroExit(svc.StatusText) {
				continue
			}
			failed = append(failed, svc)
			continue
		}
		if state == "running" {
			if health == "" || health == "healthy" {
				continue
			}
			pending = append(pending, svc)
			continue
		}
		pending = append(pending, svc)
	}
	return len(failed) == 0 && len(pending) == 0, failed, pending
}

func isCleanZeroExit(statusText string) bool {
	return strings.Contains(strings.ToLower(statusText), "exited (0)")
}

func formatServiceStatus(svc ServiceRuntime) string {
	detail := svc.State
	if svc.Health != "" {
		detail += "/" + svc.Health
	}
	if svc.StatusText != "" {
		return fmt.Sprintf("%s (%s: %s)", svc.Name, detail, svc.StatusText)
	}
	return fmt.Sprintf("%s (%s)", svc.Name, detail)
}

func writeTempFile(dir, pattern string, data []byte) (string, error) {
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

const managedFilesManifest = ".lane-files.json"

var reservedComposeFiles = map[string]struct{}{
	"compose.yaml":         {},
	"compose.yml":          {},
	"docker-compose.yaml":  {},
	"docker-compose.yml":   {},
	".env":                 {},
	managedFilesManifest:   {},
}

func validateProjectFilePath(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return "", errors.New("extra file path cannot be empty")
	}
	if strings.Contains(p, `\`) || strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("extra file path %q must be a relative slash path", raw)
	}
	clean := filepath.Clean(p)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(clean) {
		return "", fmt.Errorf("extra file path %q escapes project directory", raw)
	}
	if _, reserved := reservedComposeFiles[strings.ToLower(clean)]; reserved {
		return "", fmt.Errorf("extra file path %q conflicts with managed compose file", raw)
	}
	return clean, nil
}

func validateProjectFiles(files map[string]string) (map[string]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	cleaned := make(map[string]string, len(files))
	for raw, content := range files {
		rel, err := validateProjectFilePath(raw)
		if err != nil {
			return nil, err
		}
		cleaned[rel] = content
	}
	return cleaned, nil
}

func writeProjectFiles(projectDir string, files map[string]string) error {
	root, err := os.OpenRoot(projectDir)
	if err != nil {
		return fmt.Errorf("open project root: %w", err)
	}
	defer func() { _ = root.Close() }()

	var prevManaged []string
	hadManifest := false
	if raw, err := root.ReadFile(managedFilesManifest); err == nil {
		hadManifest = true
		_ = json.Unmarshal(raw, &prevManaged)
	}
	if len(files) == 0 && !hadManifest {
		return nil
	}

	keys := make([]string, 0, len(files))
	currentSet := make(map[string]struct{}, len(files))
	for k := range files {
		slashRel := filepath.ToSlash(k)
		keys = append(keys, slashRel)
		currentSet[slashRel] = struct{}{}
	}
	sort.Strings(keys)

	for _, slashRel := range keys {
		parent := path.Dir(slashRel)
		if parent != "." {
			var cur string
			for _, seg := range strings.Split(parent, "/") {
				if cur == "" {
					cur = seg
				} else {
					cur += "/" + seg
				}
				st, statErr := root.Lstat(cur)
				if errors.Is(statErr, os.ErrNotExist) {
					if mkErr := root.Mkdir(cur, 0o750); mkErr != nil {
						return fmt.Errorf("create dir %s: %w", cur, mkErr)
					}
					continue
				}
				if statErr != nil {
					return fmt.Errorf("inspect dir %s: %w", cur, statErr)
				}
				if st.Mode()&os.ModeSymlink != 0 || !st.IsDir() {
					return fmt.Errorf("refusing to traverse symlink or non-directory %q", cur)
				}
			}
		}

		if st, statErr := root.Lstat(slashRel); statErr == nil && st.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to overwrite symlink %q", slashRel)
		}

		if err := atomicWriteRootFile(root, slashRel, []byte(files[slashRel])); err != nil {
			return fmt.Errorf("write file %s: %w", slashRel, err)
		}
	}

	// Remove files previously written by Lane that were dropped from this release, without touching user data volumes.
	for _, oldRaw := range prevManaged {
		oldRel, err := validateProjectFilePath(oldRaw)
		if err != nil {
			continue
		}
		oldSlash := filepath.ToSlash(oldRel)
		if _, keep := currentSet[oldSlash]; keep {
			continue
		}
		st, statErr := root.Lstat(oldSlash)
		if statErr != nil || !st.Mode().IsRegular() {
			continue
		}
		_ = root.Remove(oldSlash)
		for dir := path.Dir(oldSlash); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if err := root.Remove(dir); err != nil {
				break
			}
		}
	}

	if len(keys) > 0 {
		manifestBytes, err := json.Marshal(keys)
		if err != nil {
			return fmt.Errorf("marshal managed files index: %w", err)
		}
		if err := atomicWriteRootFile(root, managedFilesManifest, manifestBytes); err != nil {
			return fmt.Errorf("write managed files index: %w", err)
		}
	} else if hadManifest {
		_ = root.Remove(managedFilesManifest)
	}
	return nil
}

func atomicWriteRootFile(root *os.Root, slashRel string, data []byte) error {
	var randBuf [8]byte
	_, _ = rand.Read(randBuf[:])
	tmpName := ".lane-file-" + hex.EncodeToString(randBuf[:])
	parent := path.Dir(slashRel)
	tmpRel := tmpName
	if parent != "." {
		tmpRel = parent + "/" + tmpName
	}

	f, err := root.OpenFile(tmpRel, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	closeErr := f.Close()
	if writeErr != nil {
		_ = root.Remove(tmpRel)
		return writeErr
	}
	if closeErr != nil {
		_ = root.Remove(tmpRel)
		return closeErr
	}
	if err := root.Rename(tmpRel, slashRel); err != nil {
		_ = root.Remove(tmpRel)
		return err
	}
	return nil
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
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(encodeDotEnvValue(vars[k]))
		b.WriteByte('\n')
	}
	return b.String()
}

func encodeDotEnvValue(v string) string {
	if isBareDotEnvValue(v) {
		return v
	}
	var b strings.Builder
	b.Grow(len(v) + 2)
	b.WriteByte('"')
	for i := 0; i < len(v); i++ {
		switch v[i] {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '$':
			// Prevent docker compose from interpolating $VAR inside literal secret values.
			b.WriteString(`$$`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteByte(v[i])
		}
	}
	b.WriteByte('"')
	return b.String()
}

func isBareDotEnvValue(v string) bool {
	if v == "" {
		return false
	}
	for i := 0; i < len(v); i++ {
		c := v[i]
		ok := (c >= 'a' && c <= 'z') ||
			(c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') ||
			c == '_' || c == '.' || c == '/' || c == ':' || c == '@' || c == '+' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}
