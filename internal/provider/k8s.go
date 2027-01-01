package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	k8sFieldManager      = "lane"
	k8sRolloutTimeout    = "120s"
	k8sManagedResources  = "deployment,statefulset,daemonset,service,ingress,configmap,secret,cronjob,job,horizontalpodautoscaler,networkpolicy"
	k8sLabelProject      = "lane.io/project"
	k8sLabelReleaseSeq   = "lane.io/release-seq"
	k8sLabelManagedBy    = "lane.io/managed-by"
	k8sAnnotationCfgHash = "lane.io/config-hash"
)

var clusterScopedK8sKinds = map[string]struct{}{
	"namespace":                        {},
	"node":                             {},
	"clusterrole":                      {},
	"clusterrolebinding":               {},
	"persistentvolume":                 {},
	"storageclass":                     {},
	"customresourcedefinition":         {},
	"priorityclass":                    {},
	"ingressclass":                     {},
	"validatingwebhookconfiguration":   {},
	"mutatingwebhookconfiguration":     {},
	"validatingadmissionpolicy":        {},
	"validatingadmissionpolicybinding": {},
	"mutatingadmissionpolicy":          {},
	"mutatingadmissionpolicybinding":   {},
	"certificatesigningrequest":        {},
	"flowschema":                       {},
	"prioritylevelconfiguration":       {},
	"volumeattachment":                 {},
	"ipaddress":                        {},
	"servicecidr":                      {},
	"tokenreview":                      {},
	"subjectaccessreview":              {},
	"selfsubjectaccessreview":          {},
	"selfsubjectrulesreview":           {},
	"componentstatus":                  {},
	"apiservice":                       {},
	"csidriver":                        {},
	"csinode":                          {},
	"runtimeclass":                     {},
}

type k8sWorkloadRef struct {
	Kind string
	Name string
}

type preparedK8sBundle struct {
	ManifestYAML  string
	Workloads     []k8sWorkloadRef
	Images        []string
	ResourceCount int
	HasEnvSecret  bool
}

// K8sExecutor runs Kubernetes project releases via kubectl.
// shortcut: delegates to kubectl CLI to keep single binary small without client-go; upgrade to dynamic SSA client when fine-grained Pod event streaming is needed.
type K8sExecutor struct{}

func NewK8sExecutor() *K8sExecutor {
	return &K8sExecutor{}
}

func (e *K8sExecutor) RunStep(ctx context.Context, req ReleaseRequest, stepKey string, onLog func(string)) error {
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return err
	}
	if err := ValidateK8sNamespace(req.K8sNamespace); err != nil {
		return err
	}
	ns := normalizeK8sNamespace(req.K8sNamespace)
	redact := MergeRedactSecrets(req.Secrets, req.Registries)
	logLine := func(s string) {
		if onLog != nil {
			onLog(RedactSecrets(s, redact))
		}
	}

	switch stepKey {
	case "preflight":
		logLine("[preflight] validating manifest and namespace " + ns + "...")
		bundle, err := prepareK8sManifests(req)
		if err != nil {
			return err
		}
		logLine(fmt.Sprintf("[preflight] parsed %d namespaced resource(s) for namespace %s", bundle.ResourceCount, ns))
		out, err := newChildCommand(ctx, "kubectl", "get", "namespace", ns).CombinedOutput()
		if err != nil {
			if isK8sNotFound(string(out)) {
				logLine("[preflight] namespace " + ns + " does not exist yet; will be created automatically")
				return nil
			}
			msg := RedactSecrets(strings.TrimSpace(string(out)), redact)
			if msg != "" {
				logLine(msg)
			}
			return fmt.Errorf("check namespace %s: %w", ns, err)
		}
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line != "" {
				logLine(line)
			}
		}
		return nil

	case "prepare":
		bundle, err := prepareK8sManifests(req)
		if err != nil {
			return err
		}
		if err := e.ensureNamespace(ctx, ns, redact, logLine); err != nil {
			return err
		}
		logLine(fmt.Sprintf(
			"[prepare] rendered %d resource(s) (lane.io/project=%s, release-seq=%d, managed-env-secret=%v); running server-side dry-run...",
			bundle.ResourceCount, req.ProjectName, req.Seq, bundle.HasEnvSecret,
		))
		return e.runKubectl(ctx, bundle.ManifestYAML, redact, logLine,
			"apply", "--server-side", "--field-manager="+k8sFieldManager, "--force-conflicts", "--dry-run=server", "-n", ns, "-f", "-")

	case "pull":
		bundle, err := prepareK8sManifests(req)
		if err != nil {
			return err
		}
		if len(bundle.Images) == 0 {
			logLine("[pull] no container image references found in manifest")
			return nil
		}
		logLine(fmt.Sprintf("[pull] verified %d workload image reference(s): %s", len(bundle.Images), strings.Join(bundle.Images, ", ")))
		return nil

	case "apply":
		bundle, err := prepareK8sManifests(req)
		if err != nil {
			return err
		}
		if err := e.ensureNamespace(ctx, ns, redact, logLine); err != nil {
			return err
		}
		logLine(fmt.Sprintf("[apply] applying %d resource(s) to namespace %s...", bundle.ResourceCount, ns))
		if err := e.runKubectl(ctx, bundle.ManifestYAML, redact, logLine,
			"apply", "--server-side", "--field-manager="+k8sFieldManager, "--force-conflicts", "-n", ns, "-f", "-"); err != nil {
			return err
		}

		// Prune stale managed resources removed from manifest_yaml (explicitly excluding PVCs).
		pruneSelector := fmt.Sprintf("%s,%s!=%d", managedSelector(req.ProjectName), k8sLabelReleaseSeq, req.Seq)
		logLine("[apply] pruning removed resources matching " + pruneSelector + "...")
		return e.runKubectl(ctx, "", redact, logLine,
			"delete", cleanupResources(req.CleanupKinds), "-n", ns, "-l", pruneSelector, "--ignore-not-found=true")

	case "verify":
		bundle, err := prepareK8sManifests(req)
		if err != nil {
			return err
		}
		for _, wl := range bundle.Workloads {
			target := wl.Kind + "/" + wl.Name
			logLine("[verify] waiting for " + target + "...")
			args := []string{"rollout", "status", target, "-n", ns, "--timeout=" + k8sRolloutTimeout}
			if wl.Kind == "pod" {
				args[0], args[1] = "wait", "--for=condition=Ready"
			}
			if err := e.runKubectl(ctx, "", redact, logLine, args...); err != nil {
				e.dumpVerifyDiagnostics(ctx, ns, req.ProjectName, redact, logLine)
				return fmt.Errorf("verify %s failed: %w", target, err)
			}
		}
		logLine("[verify] checking pods in namespace " + ns + "...")
		return e.runKubectl(ctx, "", redact, logLine, "get", "pods", "-n", ns, "-l", k8sLabelProject+"="+req.ProjectName)

	default:
		return fmt.Errorf("unknown step %q", stepKey)
	}
}

func (e *K8sExecutor) dumpVerifyDiagnostics(ctx context.Context, ns, projectName string, redact map[string]string, logLine func(string)) {
	diagCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	logLine("[verify] recent namespace events:")
	if out, err := newChildCommand(diagCtx, "kubectl", "get", "events", "-n", ns, "--sort-by=.lastTimestamp").CombinedOutput(); err == nil {
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) > 20 {
			lines = lines[len(lines)-20:]
		}
		for _, line := range lines {
			if strings.TrimSpace(line) != "" {
				logLine(line)
			}
		}
	}

	logLine("[verify] recent pod logs:")
	_ = e.runKubectl(diagCtx, "", redact, logLine,
		"logs", "-n", ns, "-l", k8sLabelProject+"="+projectName, "--tail=30", "--all-containers=true", "--ignore-errors=true")
}

var extraCleanupKinds = []string{"pod", "serviceaccount", "role", "rolebinding", "replicaset", "replicationcontroller", "poddisruptionbudget"}

func CollectK8sCleanupKinds(manifest string, vars map[string]string, kinds map[string]struct{}) error {
	// Secrets aren't in release snapshots. Keep unresolved placeholders valid in flow-style YAML.
	rendered := varExprRe.ReplaceAllString(RenderTemplateVars(manifest, vars), "placeholder")
	dec := yaml.NewDecoder(strings.NewReader(rendered))
	for {
		var doc struct{ Kind string }
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return errors.New("cannot read previously applied Kubernetes manifest")
		}
		if kind := strings.ToLower(strings.TrimSpace(doc.Kind)); slices.Contains(extraCleanupKinds, kind) {
			kinds[kind] = struct{}{}
		}
	}
}

// Only request additional list permissions for kinds this project previously applied.
func cleanupResources(kinds []string) string {
	resources := k8sManagedResources
	for _, kind := range extraCleanupKinds {
		if slices.Contains(kinds, kind) {
			resources += "," + kind
		}
	}
	return resources
}

// Controller-created pods carry the project label but must not be pruned directly.
func managedSelector(project string) string {
	return k8sLabelProject + "=" + project + "," + k8sLabelManagedBy + "=lane," + k8sLabelReleaseSeq
}

func (e *K8sExecutor) RunAction(ctx context.Context, req ActionRequest) error {
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return err
	}
	if err := ValidateK8sNamespace(req.K8sNamespace); err != nil {
		return err
	}
	ns := normalizeK8sNamespace(req.K8sNamespace)
	selector := k8sLabelProject + "=" + req.ProjectName
	switch req.Action {
	case ActionRestart:
		args := []string{"rollout", "restart", "deployment,statefulset,daemonset", "-n", ns, "-l", selector}
		out, err := newChildCommand(ctx, "kubectl", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("kubectl %s: %s (%w)", req.Action, strings.TrimSpace(string(out)), err)
		}
		return nil

	case ActionStop:
		// Suspend any project CronJobs so scheduled jobs do not fire while stopped.
		cjOut, err := newChildCommand(ctx, "kubectl", "get", "cronjob", "-n", ns, "-l", selector, "-o", "name").Output()
		if err != nil {
			return fmt.Errorf("kubectl list cronjobs: %w", err)
		}
		out, err := newChildCommand(ctx, "kubectl", "scale", "deployment,statefulset", "--replicas=0", "-n", ns, "-l", selector).CombinedOutput()
		if err != nil && !strings.Contains(strings.ToLower(string(out)), "no objects passed") {
			return fmt.Errorf("kubectl stop scale: %s (%w)", strings.TrimSpace(string(out)), err)
		}
		for _, name := range strings.Fields(string(cjOut)) {
			if pOut, pErr := newChildCommand(ctx, "kubectl", "patch", name, "-n", ns, "--type=merge", "-p", `{"spec":{"suspend":true}}`).CombinedOutput(); pErr != nil {
				return fmt.Errorf("kubectl suspend %s: %s (%w)", name, strings.TrimSpace(string(pOut)), pErr)
			}
		}
		return nil

	case ActionDown:
		// Explicitly exclude PersistentVolumeClaims to preserve user data.
		args := []string{"delete", cleanupResources(req.CleanupKinds), "-n", ns, "-l", managedSelector(req.ProjectName), "--ignore-not-found=true"}
		out, err := newChildCommand(ctx, "kubectl", args...).CombinedOutput()
		if err != nil {
			return fmt.Errorf("kubectl %s: %s (%w)", req.Action, strings.TrimSpace(string(out)), err)
		}
		return nil

	default:
		return fmt.Errorf("unsupported action %q", req.Action)
	}
}

func (e *K8sExecutor) InspectServices(ctx context.Context, req ActionRequest) ([]ServiceRuntime, error) {
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return nil, err
	}
	if err := ValidateK8sNamespace(req.K8sNamespace); err != nil {
		return nil, err
	}
	ns := normalizeK8sNamespace(req.K8sNamespace)
	selector := k8sLabelProject + "=" + req.ProjectName
	podOut, err := newChildCommand(ctx, "kubectl", "get", "pods", "-n", ns, "-l", selector, "-o", "json").CombinedOutput()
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
	if svcOut, err := newChildCommand(ctx, "kubectl", "get", "svc", "-n", ns, "-l", selector, "-o", "json").Output(); err == nil {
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
	if err := ValidateProjectName(req.ProjectName); err != nil {
		return err
	}
	if err := ValidateK8sNamespace(req.K8sNamespace); err != nil {
		return err
	}
	if err := ValidateLogService(req.Service); err != nil {
		return err
	}
	if err := ValidateLogSince(req.Since); err != nil {
		return err
	}
	if svc := strings.TrimSpace(req.Service); svc != "" {
		if err := verifyK8sPodOwner(ctx, normalizeK8sNamespace(req.K8sNamespace), svc, req.ProjectName); err != nil {
			return err
		}
	}
	args := buildK8sLogArgs(req)
	err := runStreamingCmd(ctx, "", nil, "", req.Secrets, onLine, "kubectl", args...)
	if ctx.Err() != nil {
		return nil
	}
	return err
}

func buildK8sLogArgs(req LogRequest) []string {
	ns := normalizeK8sNamespace(req.K8sNamespace)
	tail := req.Tail
	if tail <= 0 || tail > 2000 {
		tail = 200
	}
	args := []string{
		"logs",
		"--tail=" + strconv.Itoa(tail),
		"--timestamps",
		"--prefix=true",
		"--all-containers=true",
		"-n", ns,
	}
	if req.ShouldFollow() {
		args = append(args, "-f")
	}
	if since := strings.TrimSpace(req.Since); since != "" {
		if _, err := time.Parse(time.RFC3339, since); err == nil {
			args = append(args, "--since-time="+since)
		} else {
			args = append(args, "--since="+since)
		}
	}
	if svc := strings.TrimSpace(req.Service); svc != "" {
		args = append(args, "--", svc)
	} else {
		args = append(args, "-l", k8sLabelProject+"="+req.ProjectName)
	}
	return args
}

func (e *K8sExecutor) runKubectl(ctx context.Context, stdin string, secrets map[string]string, onLog func(string), args ...string) error {
	return runStreamingCmd(ctx, "", nil, stdin, secrets, onLog, "kubectl", args...)
}

func verifyK8sPodOwner(ctx context.Context, ns, podName, projectName string) error {
	checkCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	ownerOut, err := newChildCommand(
		checkCtx,
		"kubectl", "get", "pod", podName,
		"-n", ns,
		"-o", "jsonpath={.metadata.labels['lane\\.io/project']}",
	).CombinedOutput()
	if err != nil {
		return fmt.Errorf("verify pod %s: %s (%w)", podName, strings.TrimSpace(string(ownerOut)), err)
	}
	if strings.TrimSpace(string(ownerOut)) != projectName {
		return fmt.Errorf("pod %s does not belong to project %s", podName, projectName)
	}
	return nil
}

func (e *K8sExecutor) OpenExec(ctx context.Context, req ExecRequest) (ExecSession, error) {
	valid, err := ValidateExecRequest(req)
	if err != nil {
		return nil, err
	}
	ns := normalizeK8sNamespace(valid.K8sNamespace)

	// Verify the target pod belongs to this project before opening an interactive shell.
	if err := verifyK8sPodOwner(ctx, ns, valid.Service, valid.ProjectName); err != nil {
		return nil, err
	}

	args := []string{"exec", "-i", "-t", "-n", ns, valid.Service}
	if valid.Container != "" {
		args = append(args, "-c", valid.Container)
	}
	args = append(args, "--")
	args = append(args, execShellArgs(valid.Shell)...)
	return startPTYSession(ctx, "", nil, valid.Cols, valid.Rows, "kubectl", args...)
}

func (e *K8sExecutor) ensureNamespace(ctx context.Context, ns string, redact map[string]string, logLine func(string)) error {
	out, err := newChildCommand(ctx, "kubectl", "get", "namespace", ns).CombinedOutput()
	if err == nil {
		return nil
	}
	if !isK8sNotFound(string(out)) {
		return fmt.Errorf("check namespace %s: %s (%w)", ns, RedactSecrets(strings.TrimSpace(string(out)), redact), err)
	}
	logLine("[k8s] creating namespace " + ns + "...")
	createOut, createErr := newChildCommand(ctx, "kubectl", "create", "namespace", ns).CombinedOutput()
	if createErr != nil && !isK8sAlreadyExists(string(createOut)) {
		return fmt.Errorf("create namespace %s: %s (%w)", ns, RedactSecrets(strings.TrimSpace(string(createOut)), redact), createErr)
	}
	return nil
}

func isK8sNotFound(out string) bool {
	lower := strings.ToLower(out)
	return strings.Contains(lower, "notfound") || strings.Contains(lower, "not found")
}

func isK8sAlreadyExists(out string) bool {
	lower := strings.ToLower(out)
	return strings.Contains(lower, "alreadyexists") || strings.Contains(lower, "already exists")
}

func normalizeK8sNamespace(ns string) string {
	ns = strings.TrimSpace(ns)
	if ns == "" {
		return "default"
	}
	return ns
}

// prepareK8sManifests renders variables, rejects cluster-scoped resources, injects Lane project/release labels
// (and imagePullSecrets when registries exist), and appends a managed env Secret when environment variables are set.
func prepareK8sManifests(req ReleaseRequest) (preparedK8sBundle, error) {
	ns := normalizeK8sNamespace(req.K8sNamespace)
	rendered := RenderTemplateVars(req.ManifestYAML, mergedVars(req))
	seqStr := strconv.FormatInt(req.Seq, 10)
	configHash := computeK8sConfigHash(req.EnvVars, req.Secrets)

	dec := yaml.NewDecoder(strings.NewReader(rendered))
	var docs []map[string]any
	var workloads []k8sWorkloadRef
	imageSet := make(map[string]struct{})
	userDefined := make(map[string]struct{})

	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return preparedK8sBundle{}, fmt.Errorf("parse kubernetes manifest yaml: %w", err)
		}
		if len(doc) == 0 {
			continue
		}

		apiVersion := stringField(doc, "apiVersion")
		kind := stringField(doc, "kind")
		if apiVersion == "" || kind == "" {
			return preparedK8sBundle{}, errors.New("each kubernetes resource must declare apiVersion and kind")
		}
		kindLower := strings.ToLower(kind)
		if kindLower == "list" || strings.HasSuffix(kindLower, "list") {
			return preparedK8sBundle{}, fmt.Errorf("resource kind %q is not allowed; declare resources as separate YAML documents", kind)
		}
		if _, hasItems := doc["items"]; hasItems {
			return preparedK8sBundle{}, errors.New("list resources with top-level items are not allowed; declare resources as separate YAML documents")
		}
		if _, blocked := clusterScopedK8sKinds[kindLower]; blocked {
			return preparedK8sBundle{}, fmt.Errorf("cluster-scoped resource kind %q is not allowed in project manifests", kind)
		}

		meta := ensureMap(doc, "metadata")
		name := stringField(meta, "name")
		if name == "" {
			return preparedK8sBundle{}, fmt.Errorf("resource %s is missing metadata.name", kind)
		}
		if docNS := stringField(meta, "namespace"); docNS != "" && docNS != ns {
			return preparedK8sBundle{}, fmt.Errorf("resource %s/%s targets namespace %q, expected %q", kind, name, docNS, ns)
		}
		meta["namespace"] = ns

		labels := ensureMap(meta, "labels")
		labels[k8sLabelProject] = req.ProjectName
		labels[k8sLabelReleaseSeq] = seqStr
		labels[k8sLabelManagedBy] = "lane"

		userDefined[kindLower+"/"+name] = struct{}{}

		regSecretName := K8sProjectRegistrySecretName(req.ProjectName)
		if podSpec := podSpecForResource(doc, kindLower, req.ProjectName, configHash); podSpec != nil {
			collectImages(podSpec, imageSet)
			if len(req.Registries) > 0 {
				ensureImagePullSecret(podSpec, regSecretName)
			}
		}

		switch kindLower {
		case "deployment", "statefulset", "daemonset", "pod":
			workloads = append(workloads, k8sWorkloadRef{Kind: kindLower, Name: name})
		}

		docs = append(docs, doc)
	}

	if len(docs) == 0 {
		return preparedK8sBundle{}, errors.New("manifest_yaml contains no kubernetes resources")
	}

	// Store all project environment variables (and any legacy secrets) in a single managed Secret (<project>-env).
	hasEnvSecret := false
	envSecretName := req.ProjectName + "-env"
	if len(req.EnvVars) > 0 || len(req.Secrets) > 0 {
		if _, exists := userDefined["secret/"+envSecretName]; !exists {
			sdata := make(map[string]any, len(req.EnvVars)+len(req.Secrets))
			for k, v := range req.EnvVars {
				sdata[k] = v
			}
			for k, v := range req.Secrets {
				sdata[k] = v
			}
			docs = append(docs, map[string]any{
				"apiVersion": "v1",
				"kind":       "Secret",
				"type":       "Opaque",
				"metadata": map[string]any{
					"name":      envSecretName,
					"namespace": ns,
					"labels": map[string]any{
						k8sLabelProject:    req.ProjectName,
						k8sLabelReleaseSeq: seqStr,
						k8sLabelManagedBy:  "lane",
					},
				},
				"stringData": sdata,
			})
			hasEnvSecret = true
		}
	}

	if len(req.Registries) > 0 {
		regSecretName := K8sProjectRegistrySecretName(req.ProjectName)
		if _, exists := userDefined["secret/"+regSecretName]; !exists {
			cfgJSON, err := BuildDockerConfigJSON(nil, req.Registries)
			if err != nil {
				return preparedK8sBundle{}, fmt.Errorf("build registry secret: %w", err)
			}
			docs = append(docs, map[string]any{
				"apiVersion": "v1",
				"kind":       "Secret",
				"type":       "kubernetes.io/dockerconfigjson",
				"metadata": map[string]any{
					"name":      regSecretName,
					"namespace": ns,
					"labels": map[string]any{
						k8sLabelProject:    req.ProjectName,
						k8sLabelReleaseSeq: seqStr,
						k8sLabelManagedBy:  "lane",
					},
				},
				"data": map[string]any{
					".dockerconfigjson": base64.StdEncoding.EncodeToString(cfgJSON),
				},
			})
		}
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	for _, doc := range docs {
		if err := enc.Encode(doc); err != nil {
			return preparedK8sBundle{}, fmt.Errorf("encode kubernetes manifest yaml: %w", err)
		}
	}
	if err := enc.Close(); err != nil {
		return preparedK8sBundle{}, fmt.Errorf("finalize kubernetes manifest yaml: %w", err)
	}

	images := make([]string, 0, len(imageSet))
	for img := range imageSet {
		images = append(images, img)
	}
	sort.Strings(images)

	return preparedK8sBundle{
		ManifestYAML:  buf.String(),
		Workloads:     workloads,
		Images:        images,
		ResourceCount: len(docs),
		HasEnvSecret:  hasEnvSecret,
	}, nil
}

// podSpecForResource ensures lane.io/project and lane.io/config-hash are injected on PodTemplate metadata,
// ensures CronJobs resume (suspend=false) unless explicitly suspended, and returns the pod spec map.
func podSpecForResource(doc map[string]any, kindLower, projectName, configHash string) map[string]any {
	switch kindLower {
	case "deployment", "statefulset", "daemonset", "replicaset", "replicationcontroller", "job":
		spec := getMap(doc, "spec")
		if spec == nil {
			return nil
		}
		tmpl := ensureMap(spec, "template")
		tMeta := ensureMap(tmpl, "metadata")
		tLabels := ensureMap(tMeta, "labels")
		tLabels[k8sLabelProject] = projectName
		if configHash != "" {
			tAnns := ensureMap(tMeta, "annotations")
			tAnns[k8sAnnotationCfgHash] = configHash
		}
		return getMap(tmpl, "spec")

	case "cronjob":
		spec := getMap(doc, "spec")
		if spec == nil {
			return nil
		}
		// Explicitly reset suspend=false when omitted so redeploying a stopped CronJob resumes it under SSA.
		if _, hasSuspend := spec["suspend"]; !hasSuspend {
			spec["suspend"] = false
		}
		jt := getMap(spec, "jobTemplate")
		if jt == nil {
			return nil
		}
		jtSpec := getMap(jt, "spec")
		if jtSpec == nil {
			return nil
		}
		tmpl := ensureMap(jtSpec, "template")
		tMeta := ensureMap(tmpl, "metadata")
		tLabels := ensureMap(tMeta, "labels")
		tLabels[k8sLabelProject] = projectName
		if configHash != "" {
			tAnns := ensureMap(tMeta, "annotations")
			tAnns[k8sAnnotationCfgHash] = configHash
		}
		return getMap(tmpl, "spec")

	case "pod":
		return getMap(doc, "spec")
	default:
		return nil
	}
}

func computeK8sConfigHash(envVars, secrets map[string]string) string {
	if len(envVars) == 0 && len(secrets) == 0 {
		return ""
	}
	h := sha256.New()
	writeMap := func(prefix string, m map[string]string) {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			v := m[k]
			_, _ = fmt.Fprintf(h, "%s:%d:%s=%d:%s\n", prefix, len(k), k, len(v), v)
		}
	}
	writeMap("env", envVars)
	writeMap("sec", secrets)
	sum := h.Sum(nil)
	return hex.EncodeToString(sum[:16])
}

func collectImages(podSpec map[string]any, dst map[string]struct{}) {
	for _, field := range []string{"initContainers", "containers"} {
		list, ok := podSpec[field].([]any)
		if !ok {
			continue
		}
		for _, item := range list {
			c, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if img := stringField(c, "image"); img != "" {
				dst[img] = struct{}{}
			}
		}
	}
}

func ensureImagePullSecret(podSpec map[string]any, secretName string) {
	existing, _ := podSpec["imagePullSecrets"].([]any)
	for _, item := range existing {
		if m, ok := item.(map[string]any); ok && stringField(m, "name") == secretName {
			return
		}
	}
	podSpec["imagePullSecrets"] = append(existing, map[string]any{"name": secretName})
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func getMap(m map[string]any, key string) map[string]any {
	v, ok := m[key]
	if !ok || v == nil {
		return nil
	}
	sub, _ := v.(map[string]any)
	return sub
}

func ensureMap(m map[string]any, key string) map[string]any {
	if sub := getMap(m, key); sub != nil {
		return sub
	}
	sub := make(map[string]any)
	m[key] = sub
	return sub
}
