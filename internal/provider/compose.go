package provider

import (
	"bufio"
	"context"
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
	logLine := func(s string) {
		if onLog != nil {
			onLog(RedactSecrets(s, req.Secrets))
		}
	}

	switch stepKey {
	case "preflight":
		logLine("[preflight] checking docker compose availability...")
		if err := e.runCmd(ctx, "", req.Secrets, logLine, "docker", "compose", "version"); err != nil {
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
		return e.runCmd(ctx, dir, req.Secrets, logLine, "docker", "compose", "-p", req.ProjectName, "config", "--quiet")

	case "pull":
		logLine("[pull] pulling images for project " + req.ProjectName + "...")
		return e.runCmd(ctx, dir, req.Secrets, logLine, "docker", "compose", "-p", req.ProjectName, "pull")

	case "apply":
		logLine("[apply] running docker compose up -d --remove-orphans...")
		return e.runCmd(ctx, dir, req.Secrets, logLine, "docker", "compose", "-p", req.ProjectName, "up", "-d", "--remove-orphans")

	case "verify":
		logLine("[verify] checking container status...")
		return e.runCmd(ctx, dir, req.Secrets, logLine, "docker", "compose", "-p", req.ProjectName, "ps")

	default:
		return fmt.Errorf("unknown step %q", stepKey)
	}
}

func (e *ComposeExecutor) RunAction(ctx context.Context, req ActionRequest) error {
	dir := e.projectDir(req.ProjectName)
	var args []string
	switch req.Action {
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

func (e *ComposeExecutor) runCmd(ctx context.Context, dir string, secrets map[string]string, onLog func(string), name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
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
