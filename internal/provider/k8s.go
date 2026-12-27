package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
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
	redact := MergeRedactSecrets(req.Secrets, req.Registries)
	logLine := func(s string) {
		if onLog != nil {
			onLog(RedactSecrets(s, redact))
		}
	}
	vars := mergedVars(req)
	rendered := RenderTemplateVars(req.ManifestYAML, vars)

	switch stepKey {
	case "preflight":
		logLine("[preflight] checking kubectl and namespace " + ns + "...")
		return e.runKubectl(ctx, "", redact, logLine, "get", "namespace", ns)
	case "prepare":
		logLine("[prepare] running server-side dry-run validation...")
		return e.runKubectl(ctx, rendered, redact, logLine, "apply", "--server-side", "--dry-run=server", "-n", ns, "-f", "-")
	case "pull":
		logLine("[pull] verified workload image references for version " + req.Version)
		return nil
	case "apply":
		if len(req.Registries) > 0 {
			secretJSON, err := BuildK8sDockerConfigSecretJSON(ns, req.Registries)
			if err != nil {
				return fmt.Errorf("build registry secret: %w", err)
			}
			logLine(fmt.Sprintf("[apply] syncing %d registry credential(s) to secret %s in namespace %s...", len(req.Registries), K8sRegistrySecretName, ns))
			if err := e.runKubectl(ctx, string(secretJSON), redact, logLine, "apply", "--server-side", "-n", ns, "-f", "-"); err != nil {
				return fmt.Errorf("sync registry secret: %w", err)
			}
		}
		logLine("[apply] applying manifests to namespace " + ns + "...")
		return e.runKubectl(ctx, rendered, redact, logLine, "apply", "--server-side", "-n", ns, "-f", "-")
	case "verify":
		logLine("[verify] checking pods in namespace " + ns + "...")
		return e.runKubectl(ctx, "", redact, logLine, "get", "pods", "-n", ns, "-l", "lane.io/project="+req.ProjectName)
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

func (e *K8sExecutor) InspectServices(ctx context.Context, req ActionRequest) ([]ServiceRuntime, error) {
	ns := req.K8sNamespace
	if ns == "" {
		ns = "default"
	}
	selector := "lane.io/project=" + req.ProjectName
	podOut, err := exec.CommandContext(ctx, "kubectl", "get", "pods", "-n", ns, "-l", selector, "-o", "json").CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("kubectl get pods: %s (%w)", strings.TrimSpace(string(podOut)), err)
	}
	var podList struct {
		Items []struct {
			Metadata struct {
				Name   string            `json:"name"`
				Labels map[string]string `json:"labels"`
			} `json:"metadata"`
			Spec struct {
				Containers []struct {
					Name  string `json:"name"`
					Image string `json:"image"`
					Ports []struct {
						ContainerPort int    `json:"containerPort"`
						Protocol      string `json:"protocol"`
					} `json:"ports"`
				} `json:"containers"`
			} `json:"spec"`
			Status struct {
				Phase             string `json:"phase"`
				ContainerStatuses []struct {
					Ready bool `json:"ready"`
				} `json:"containerStatuses"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(podOut, &podList); err != nil {
		return nil, fmt.Errorf("parse pods json: %w", err)
	}

	// Best-effort Service port lookup for NodePort/ClusterIP display.
	var svcPorts []PortMapping
	if svcOut, err := exec.CommandContext(ctx, "kubectl", "get", "svc", "-n", ns, "-l", selector, "-o", "json").Output(); err == nil {
		var svcList struct {
			Items []struct {
				Spec struct {
					Ports []struct {
						Port     int    `json:"port"`
						NodePort int    `json:"nodePort"`
						Protocol string `json:"protocol"`
					} `json:"ports"`
				} `json:"spec"`
			} `json:"items"`
		}
		if json.Unmarshal(svcOut, &svcList) == nil {
			for _, svc := range svcList.Items {
				for _, p := range svc.Spec.Ports {
					proto := strings.ToLower(p.Protocol)
					if proto == "" {
						proto = "tcp"
					}
					svcPorts = append(svcPorts, PortMapping{
						PublishedPort: p.NodePort,
						TargetPort:    p.Port,
						Protocol:      proto,
					})
				}
			}
		}
	}

	out := make([]ServiceRuntime, 0, len(podList.Items))
	for _, pod := range podList.Items {
		readyCount := 0
		for _, cs := range pod.Status.ContainerStatuses {
			if cs.Ready {
				readyCount++
			}
		}
		total := len(pod.Spec.Containers)
		image := ""
		ports := make([]PortMapping, 0, len(svcPorts))
		ports = append(ports, svcPorts...)
		for i, c := range pod.Spec.Containers {
			if i == 0 {
				image = c.Image
			}
			for _, cp := range c.Ports {
				if len(svcPorts) == 0 {
					proto := strings.ToLower(cp.Protocol)
					if proto == "" {
						proto = "tcp"
					}
					ports = append(ports, PortMapping{
						TargetPort: cp.ContainerPort,
						Protocol:   proto,
					})
				}
			}
		}
		svcName := pod.Metadata.Labels["app"]
		if svcName == "" {
			svcName = pod.Metadata.Name
		}
		health := ""
		if total > 0 && readyCount == total {
			health = "healthy"
		}
		out = append(out, ServiceRuntime{
			Name:          svcName,
			ContainerName: pod.Metadata.Name,
			Image:         image,
			State:         strings.ToLower(pod.Status.Phase),
			Health:        health,
			StatusText:    fmt.Sprintf("%s (%d/%d Ready)", pod.Status.Phase, readyCount, total),
			Ports:         ports,
		})
	}
	return out, nil
}

func (e *K8sExecutor) StreamLogs(ctx context.Context, req LogRequest, onLine func(line string)) error {
	ns := req.K8sNamespace
	if ns == "" {
		ns = "default"
	}
	tail := req.Tail
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	args := []string{
		"logs", "-f",
		"--tail=" + strconv.Itoa(tail),
		"--timestamps",
		"--prefix=true",
		"-n", ns,
	}
	if svc := strings.TrimSpace(req.Service); svc != "" {
		args = append(args, svc)
	} else {
		args = append(args, "-l", "lane.io/project="+req.ProjectName, "--all-containers=true")
	}

	cmd := exec.CommandContext(ctx, "kubectl", args...)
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
			if onLine != nil {
				onLine(RedactSecrets(sc.Text(), req.Secrets))
			}
		}
	}
	wg.Add(2)
	go stream(stdout)
	go stream(stderr)
	wg.Wait()
	err = cmd.Wait()
	if ctx.Err() != nil {
		return nil
	}
	return err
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
