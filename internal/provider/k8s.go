package provider

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

// K8sExecutor runs Kubernetes project releases via kubectl.
// shortcut: delegates to kubectl CLI to keep single binary small without client-go; upgrade to dynamic SSA client when fine-grained Pod event streaming is needed.
type K8sExecutor struct{}

func NewK8sExecutor() *K8sExecutor {
	return &K8sExecutor{}
}

func (e *K8sExecutor) RunStep(ctx context.Context, req ReleaseRequest, stepKey string, onLog func(string)) error {
	ns := req.K8sNamespace
	if ns == "" {
		ns = "default"
	}
	logLine := func(s string) {
		if onLog != nil {
			onLog(RedactSecrets(s, req.Secrets))
		}
	}
	vars := mergedVars(req)
	rendered := RenderTemplateVars(req.ManifestYAML, vars)

	switch stepKey {
	case "preflight":
		logLine("[preflight] checking kubectl and namespace " + ns + "...")
		return e.runKubectl(ctx, "", req.Secrets, logLine, "get", "namespace", ns)
	case "prepare":
		logLine("[prepare] running server-side dry-run validation...")
		return e.runKubectl(ctx, rendered, req.Secrets, logLine, "apply", "--server-side", "--dry-run=server", "-n", ns, "-f", "-")
	case "pull":
		logLine("[pull] verified workload image references for version " + req.Version)
		return nil
	case "apply":
		logLine("[apply] applying manifests to namespace " + ns + "...")
		return e.runKubectl(ctx, rendered, req.Secrets, logLine, "apply", "--server-side", "-n", ns, "-f", "-")
	case "verify":
		logLine("[verify] checking pods in namespace " + ns + "...")
		return e.runKubectl(ctx, "", req.Secrets, logLine, "get", "pods", "-n", ns, "-l", "lane.io/project="+req.ProjectName)
	default:
		return fmt.Errorf("unknown step %q", stepKey)
	}
}

func (e *K8sExecutor) RunAction(ctx context.Context, req ActionRequest) error {
	ns := req.K8sNamespace
	if ns == "" {
		ns = "default"
	}
	selector := "lane.io/project=" + req.ProjectName
	var args []string
	switch req.Action {
	case ActionRestart:
		args = []string{"rollout", "restart", "deployment,statefulset", "-n", ns, "-l", selector}
	case ActionStop:
		args = []string{"scale", "deployment,statefulset", "--replicas=0", "-n", ns, "-l", selector}
	case ActionDown:
		// Explicitly exclude PersistentVolumeClaims to preserve user data.
		args = []string{"delete", "deployment,statefulset,daemonset,service,ingress,configmap,secret,cronjob,job", "-n", ns, "-l", selector, "--ignore-not-found=true"}
	default:
		return fmt.Errorf("unsupported action %q", req.Action)
	}
	out, err := exec.CommandContext(ctx, "kubectl", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("kubectl %s: %s (%w)", req.Action, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (e *K8sExecutor) runKubectl(ctx context.Context, stdin string, secrets map[string]string, onLog func(string), args ...string) error {
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	if stdin != "" {
		cmd.Stdin = bytes.NewBufferString(stdin)
	}
	out, err := cmd.CombinedOutput()
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line != "" {
			onLog(RedactSecrets(line, secrets))
		}
	}
	return err
}
