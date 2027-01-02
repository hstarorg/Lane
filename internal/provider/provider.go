package provider

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/db"
)

type RuntimeAction string

const (
	ActionStart   RuntimeAction = "start"
	ActionRestart RuntimeAction = "restart"
	ActionStop    RuntimeAction = "stop"
	ActionDown    RuntimeAction = "down"
)

type ReleaseRequest struct {
	ProjectName  string            `json:"project_name"`
	TargetType   db.TargetType     `json:"target_type"`
	ReleaseID    int64             `json:"release_id"`
	Seq          int64             `json:"seq"`
	Version      string            `json:"version"`
	ManifestYAML string            `json:"manifest_yaml"`
	Files        map[string]string `json:"files,omitempty"`
	K8sNamespace string            `json:"k8s_namespace"`
	EnvVars      map[string]string `json:"env_vars"`
	Secrets      map[string]string `json:"secrets"`
	Registries   []RegistryAuth    `json:"registries,omitempty"`
	CleanupKinds []string          `json:"k8s_cleanup_kinds,omitempty"`
}

type ReleaseStepPayload struct {
	StepKey string         `json:"step_key"`
	Request ReleaseRequest `json:"request"`
}

type ActionRequest struct {
	ProjectName  string        `json:"project_name"`
	TargetType   db.TargetType `json:"target_type"`
	K8sNamespace string        `json:"k8s_namespace"`
	Action       RuntimeAction `json:"action"`
	CleanupKinds []string      `json:"k8s_cleanup_kinds,omitempty"`
}

type LogRequest struct {
	ProjectName  string            `json:"project_name"`
	TargetType   db.TargetType     `json:"target_type"`
	K8sNamespace string            `json:"k8s_namespace"`
	Service      string            `json:"service"`
	Tail         int               `json:"tail"`
	Follow       *bool             `json:"follow,omitempty"`
	Since        string            `json:"since,omitempty"`
	Secrets      map[string]string `json:"-"`
}

func (r LogRequest) ShouldFollow() bool {
	return r.Follow == nil || *r.Follow
}

type SystemInfo struct {
	Hostname       string    `json:"hostname"`
	OS             string    `json:"os"`
	Arch           string    `json:"arch"`
	CPUs           int       `json:"cpus"`
	MemTotalBytes  uint64    `json:"mem_total_bytes,omitempty"`
	MemAvailBytes  uint64    `json:"mem_avail_bytes,omitempty"`
	DiskPath       string    `json:"disk_path,omitempty"`
	DiskTotalBytes uint64    `json:"disk_total_bytes,omitempty"`
	DiskFreeBytes  uint64    `json:"disk_free_bytes,omitempty"`
	WorkDir        string    `json:"work_dir,omitempty"`
	RuntimeVersion string    `json:"runtime_version,omitempty"`
	CollectedAt    time.Time `json:"collected_at"`
}

type RegistryTestResult struct {
	OK     bool   `json:"ok"`
	Server string `json:"server"`
	Error  string `json:"error,omitempty"`
}

type PortMapping struct {
	HostIP        string `json:"host_ip,omitempty"`
	PublishedPort int    `json:"published_port,omitempty"`
	TargetPort    int    `json:"target_port"`
	Protocol      string `json:"protocol"`
}

type ServiceRuntime struct {
	Name          string        `json:"name"`
	ContainerName string        `json:"container_name"`
	Image         string        `json:"image"`
	State         string        `json:"state"`
	Health        string        `json:"health,omitempty"`
	StatusText    string        `json:"status_text"`
	Ports         []PortMapping `json:"ports"`
}

// Executor executes release steps, runtime actions, inspection, and log streaming against a concrete target runtime.
type Executor interface {
	RunStep(ctx context.Context, req ReleaseRequest, stepKey string, onLog func(string)) error
	RunAction(ctx context.Context, req ActionRequest) error
	InspectServices(ctx context.Context, req ActionRequest) ([]ServiceRuntime, error)
	StreamLogs(ctx context.Context, req LogRequest, onLine func(line string)) error
}

// ProjectLocker prevents concurrent releases, runtime actions or deletion on the same project.
type ProjectLocker struct {
	mu     sync.Mutex
	locked map[string]struct{}
}

func NewProjectLocker() *ProjectLocker {
	return &ProjectLocker{locked: make(map[string]struct{})}
}

func (l *ProjectLocker) TryLock(name string) (func(), bool) {
	name = strings.ToLower(strings.TrimSpace(name))
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, busy := l.locked[name]; busy {
		return nil, false
	}
	l.locked[name] = struct{}{}
	return func() {
		l.mu.Lock()
		delete(l.locked, name)
		l.mu.Unlock()
	}, true
}

func DetectLocalDocker(ctx context.Context) (db.TargetAgentInfo, bool) {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	out, err := newChildCommand(probeCtx, "docker", "compose", "version", "--short").CombinedOutput()
	if err != nil {
		return db.TargetAgentInfo{}, false
	}
	composeVer := strings.TrimSpace(string(out))

	infoOut, err := newChildCommand(probeCtx, "docker", "info", "--format", "{{.ServerVersion}}\t{{.Name}}").CombinedOutput()
	if err != nil {
		return db.TargetAgentInfo{}, false
	}
	dockerVer, dockerHost := parseDockerInfoOutput(string(infoOut))
	hostname := dockerHost
	if hostname == "" {
		hostname, _ = os.Hostname()
	}

	return db.TargetAgentInfo{
		Hostname:       hostname,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		AgentVersion:   "built-in",
		RuntimeVersion: "Docker " + dockerVer + " · Compose " + composeVer,
		WorkDir:        "data/projects",
	}, true
}

func parseDockerInfoOutput(raw string) (serverVersion string, hostName string) {
	line := strings.TrimSpace(raw)
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	ver, host, _ := strings.Cut(line, "\t")
	return strings.TrimSpace(ver), strings.TrimSpace(host)
}

func DetectLocalK8s() (db.TargetAgentInfo, bool) {
	if _, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token"); err != nil {
		return db.TargetAgentInfo{}, false
	}
	hostname, _ := os.Hostname()
	return db.TargetAgentInfo{
		Hostname:       hostname,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		AgentVersion:   "built-in",
		RuntimeVersion: "Kubernetes (in-cluster)",
		WorkDir:        "in-cluster",
	}, true
}

func ProbeAgentEnvironment(ctx context.Context, agentVersion, workDir, hostnameOverride string) (db.TargetAgentInfo, []db.TargetType) {
	hostname := strings.TrimSpace(hostnameOverride)
	if hostname == "" {
		hostname, _ = os.Hostname()
	}
	info := db.TargetAgentInfo{
		Hostname:     hostname,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		AgentVersion: agentVersion,
		WorkDir:      workDir,
	}
	caps := make([]db.TargetType, 0, 2)
	var runtimes []string

	if dockerInfo, ok := DetectLocalDocker(ctx); ok {
		caps = append(caps, db.TargetTypeDockerCompose)
		runtimes = append(runtimes, dockerInfo.RuntimeVersion)
		// Prefer the Docker daemon's host name over the container's random ID when running containerized.
		if strings.TrimSpace(hostnameOverride) == "" && dockerInfo.Hostname != "" {
			info.Hostname = dockerInfo.Hostname
		}
	}

	inCluster := false
	if _, err := os.Stat("/var/run/secrets/kubernetes.io/serviceaccount/token"); err == nil {
		inCluster = true
	}
	if inCluster || hasConfiguredK8s(ctx) {
		caps = append(caps, db.TargetTypeKubernetes)
		if inCluster {
			runtimes = append(runtimes, "Kubernetes (in-cluster)")
			if len(caps) == 1 {
				info.WorkDir = "in-cluster"
			}
		} else {
			runtimes = append(runtimes, "Kubernetes (kubectl)")
		}
	}

	info.RuntimeVersion = strings.Join(runtimes, " / ")
	return info, caps
}

func hasConfiguredK8s(ctx context.Context) bool {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Require a configured kubeconfig context so bundled kubectl in Docker-only containers does not advertise K8s.
	out, err := newChildCommand(probeCtx, "kubectl", "config", "current-context").Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

var (
	varExprRe      = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)
	projectSlugRe  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$|^[a-z0-9]$`)
	k8sNamespaceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,61}[a-z0-9]$|^[a-z0-9]$`)
	logServiceRe   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,252}$`)
)

func ValidateProjectName(name string) error {
	if !projectSlugRe.MatchString(name) {
		return fmt.Errorf("invalid project name %q", name)
	}
	return nil
}

func ValidateK8sNamespace(ns string) error {
	trimmed := strings.TrimSpace(ns)
	if trimmed == "" {
		return nil
	}
	if !k8sNamespaceRe.MatchString(trimmed) {
		return fmt.Errorf("invalid kubernetes namespace %q", ns)
	}
	return nil
}

func ValidateLogService(svc string) error {
	trimmed := strings.TrimSpace(svc)
	if trimmed == "" {
		return nil
	}
	if !logServiceRe.MatchString(trimmed) {
		return fmt.Errorf("invalid service or pod name %q", svc)
	}
	return nil
}

func ValidateLogSince(since string) error {
	trimmed := strings.TrimSpace(since)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(trimmed, "-") {
		return errors.New("invalid log since value")
	}
	if _, err := time.Parse(time.RFC3339, trimmed); err == nil {
		return nil
	}
	if d, err := time.ParseDuration(trimmed); err == nil && d > 0 {
		return nil
	}
	return fmt.Errorf("invalid log since value %q", since)
}

func RenderTemplateVars(input string, vars map[string]string) string {
	return varExprRe.ReplaceAllStringFunc(input, func(match string) string {
		sub := varExprRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		if val, ok := vars[sub[1]]; ok && val != "" {
			return val
		}
		if len(sub) >= 3 && strings.Contains(match, ":-") {
			return sub[2]
		}
		return match
	})
}

func RedactSecrets(text string, secrets map[string]string) string {
	if text == "" || len(secrets) == 0 {
		return text
	}
	seen := make(map[string]struct{}, len(secrets))
	needles := make([]string, 0, len(secrets))
	add := func(s string, minLen int) {
		if len(s) < minLen {
			return
		}
		if _, dup := seen[s]; dup {
			return
		}
		seen[s] = struct{}{}
		needles = append(needles, s)
	}
	for _, v := range secrets {
		add(v, 2)
		if strings.ContainsAny(v, "\r\n") {
			for _, line := range strings.Split(v, "\n") {
				line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
				add(line, 4)
			}
		}
	}
	// Replace longest secrets first so a shorter substring secret cannot break redaction of a longer one.
	sort.Slice(needles, func(i, j int) bool {
		return len(needles[i]) > len(needles[j])
	})
	out := text
	for _, n := range needles {
		out = strings.ReplaceAll(out, n, "***")
	}
	return out
}

func sanitizedChildEnv(base []string, extra []string) []string {
	out := make([]string, 0, len(base)+len(extra))
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		// Never expose control-plane secrets (LANE_SECRET_KEY, LANE_AGENT_TOKEN, LANE_DB, etc.) to child CLIs.
		if strings.HasPrefix(strings.ToUpper(key), "LANE_") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, extra...)
}

func newChildCommand(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = sanitizedChildEnv(os.Environ(), nil)
	return cmd
}

const maxStreamingLogLineBytes = 512 * 1024

func readStreamingLines(r io.Reader, onLine func(string)) {
	br := bufio.NewReaderSize(r, 64*1024)
	var buf bytes.Buffer
	truncated := false
	emit := func() {
		if onLine != nil {
			line := strings.TrimSuffix(buf.String(), "\r")
			if truncated {
				line += " ...[truncated]"
			}
			onLine(line)
		}
		buf.Reset()
		truncated = false
	}
	for {
		chunk, isPrefix, err := br.ReadLine()
		if len(chunk) > 0 && !truncated {
			remain := maxStreamingLogLineBytes - buf.Len()
			if len(chunk) > remain {
				buf.Write(chunk[:remain])
				truncated = true
			} else {
				buf.Write(chunk)
			}
		}
		if err != nil {
			if buf.Len() > 0 || truncated {
				emit()
			}
			return
		}
		if !isPrefix {
			emit()
		}
	}
}

func runStreamingCmd(
	ctx context.Context,
	dir string,
	extraEnv []string,
	stdin string,
	secrets map[string]string,
	onLog func(string),
	name string,
	args ...string,
) error {
	cmd := exec.CommandContext(ctx, name, args...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = sanitizedChildEnv(os.Environ(), extraEnv)
	if stdin != "" {
		cmd.Stdin = bytes.NewBufferString(stdin)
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
	var logMu sync.Mutex
	stream := func(r io.Reader) {
		defer wg.Done()
		readStreamingLines(r, func(raw string) {
			if onLog != nil {
				line := RedactSecrets(raw, secrets)
				logMu.Lock()
				onLog(line)
				logMu.Unlock()
			}
		})
	}
	wg.Add(2)
	go stream(stdout)
	go stream(stderr)
	wg.Wait()
	return cmd.Wait()
}
