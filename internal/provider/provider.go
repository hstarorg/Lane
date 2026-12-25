package provider

import (
	"context"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/hstarorg/lane/internal/db"
)

type RuntimeAction string

const (
	ActionRestart RuntimeAction = "restart"
	ActionStop    RuntimeAction = "stop"
	ActionDown    RuntimeAction = "down"
)

type ReleaseRequest struct {
	ProjectName  string
	TargetType   db.TargetType
	ReleaseID    int64
	Seq          int64
	Version      string
	ManifestYAML string
	K8sNamespace string
	EnvVars      map[string]string
	Secrets      map[string]string
}

type ActionRequest struct {
	ProjectName  string
	TargetType   db.TargetType
	K8sNamespace string
	Action       RuntimeAction
}

// Executor executes release steps and runtime actions against a concrete target runtime.
type Executor interface {
	RunStep(ctx context.Context, req ReleaseRequest, stepKey string, onLog func(string)) error
	RunAction(ctx context.Context, req ActionRequest) error
}

// ProjectLocker prevents concurrent releases or runtime actions on the same project.
type ProjectLocker struct {
	mu     sync.Mutex
	locked map[int64]struct{}
}

func NewProjectLocker() *ProjectLocker {
	return &ProjectLocker{locked: make(map[int64]struct{})}
}

func (l *ProjectLocker) TryLock(projectID int64) (func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if _, busy := l.locked[projectID]; busy {
		return nil, false
	}
	l.locked[projectID] = struct{}{}
	return func() {
		l.mu.Lock()
		delete(l.locked, projectID)
		l.mu.Unlock()
	}, true
}

func DetectLocalDocker(ctx context.Context) (db.TargetAgentInfo, bool) {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	out, err := exec.CommandContext(probeCtx, "docker", "compose", "version", "--short").CombinedOutput()
	if err != nil {
		return db.TargetAgentInfo{}, false
	}
	composeVer := strings.TrimSpace(string(out))

	infoOut, err := exec.CommandContext(probeCtx, "docker", "info", "--format", "{{.ServerVersion}}").CombinedOutput()
	if err != nil {
		return db.TargetAgentInfo{}, false
	}
	dockerVer := strings.TrimSpace(string(infoOut))
	hostname, _ := os.Hostname()

	return db.TargetAgentInfo{
		Hostname:       hostname,
		OS:             runtime.GOOS,
		Arch:           runtime.GOARCH,
		AgentVersion:   "built-in",
		RuntimeVersion: "Docker " + dockerVer + " · Compose " + composeVer,
		WorkDir:        "data/projects",
	}, true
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

var varExprRe = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::-([^}]*))?\}`)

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
	out := text
	for _, v := range secrets {
		if len(v) >= 2 {
			out = strings.ReplaceAll(out, v, "***")
		}
	}
	return out
}
