package provider

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestPrepareK8sManifestsLabelsSecretsAndRegistries(t *testing.T) {
	manifest := `
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
spec:
  replicas: 1
  selector:
    matchLabels:
      app: web
  template:
    metadata:
      labels:
        app: web
    spec:
      containers:
        - name: app
          image: ghcr.io/acme/web:${VERSION}
---
apiVersion: batch/v1
kind: CronJob
metadata:
  name: cleanup
spec:
  schedule: "0 3 * * *"
  jobTemplate:
    spec:
      template:
        spec:
          containers:
            - name: job
              image: busybox:1.37
          restartPolicy: OnFailure
---
apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  selector:
    app: web
  ports:
    - port: 80
`

	bundle, err := prepareK8sManifests(ReleaseRequest{
		ProjectName:  "demo-app",
		Seq:          7,
		Version:      "1.2.3",
		ManifestYAML: manifest,
		K8sNamespace: "prod",
		EnvVars:      map[string]string{"APP_ENV": "production"},
		Secrets:      map[string]string{"DB_PASS": "s3cr3t"},
		Registries:   []RegistryAuth{{Server: "ghcr.io", Username: "u", Password: "p"}},
	})
	if err != nil {
		t.Fatalf("prepareK8sManifests: %v", err)
	}

	// 3 user resources + 1 managed env Secret + 1 project-scoped registry Secret = 5 resources.
	if bundle.ResourceCount != 5 || !bundle.HasEnvSecret {
		t.Fatalf("unexpected bundle counts: %+v", bundle)
	}
	if len(bundle.Workloads) != 1 || bundle.Workloads[0].Kind != "deployment" || bundle.Workloads[0].Name != "web" {
		t.Fatalf("unexpected workloads: %+v", bundle.Workloads)
	}
	if len(bundle.Images) != 2 || bundle.Images[0] != "busybox:1.37" || bundle.Images[1] != "ghcr.io/acme/web:1.2.3" {
		t.Fatalf("unexpected images: %+v", bundle.Images)
	}

	// Decode every emitted document and verify labels, namespaces, pod labels, and pull secrets.
	dec := yaml.NewDecoder(strings.NewReader(bundle.ManifestYAML))
	byKindName := make(map[string]map[string]any)
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("decode emitted yaml: %v", err)
		}
		meta := getMap(doc, "metadata")
		if stringField(meta, "namespace") != "prod" {
			t.Fatalf("expected namespace prod on %s, got %v", doc["kind"], meta["namespace"])
		}
		labels := getMap(meta, "labels")
		if stringField(labels, k8sLabelProject) != "demo-app" || stringField(labels, k8sLabelReleaseSeq) != "7" {
			t.Fatalf("missing lane labels on %s/%s: %+v", doc["kind"], meta["name"], labels)
		}
		byKindName[strings.ToLower(stringField(doc, "kind"))+"/"+stringField(meta, "name")] = doc
	}

	dep := byKindName["deployment/web"]
	podMeta := getMap(getMap(getMap(dep, "spec"), "template"), "metadata")
	podLabels := getMap(podMeta, "labels")
	if stringField(podLabels, k8sLabelProject) != "demo-app" || stringField(podLabels, "app") != "web" {
		t.Fatalf("deployment pod template labels = %+v", podLabels)
	}
	if _, hasSeq := podLabels[k8sLabelReleaseSeq]; hasSeq {
		t.Fatalf("release-seq should not be injected onto pod template labels")
	}
	podAnns := getMap(podMeta, "annotations")
	hash1 := stringField(podAnns, k8sAnnotationCfgHash)
	if len(hash1) != 32 {
		t.Fatalf("expected 32-char config-hash annotation, got %q", hash1)
	}
	hashChanged := computeK8sConfigHash(map[string]string{"APP_ENV": "staging"}, map[string]string{"DB_PASS": "s3cr3t"})
	if hashChanged == hash1 {
		t.Fatalf("expected config-hash to change when env vars change")
	}
	pullSecrets, _ := getMap(getMap(getMap(dep, "spec"), "template"), "spec")["imagePullSecrets"].([]any)
	wantPullSecret := K8sProjectRegistrySecretName("demo-app")
	if len(pullSecrets) != 1 || stringField(pullSecrets[0].(map[string]any), "name") != wantPullSecret {
		t.Fatalf("expected %s pull secret, got %+v", wantPullSecret, pullSecrets)
	}
	if _, ok := byKindName["secret/"+wantPullSecret]; !ok {
		t.Fatalf("expected project-scoped registry secret %s in rendered k8s bundle", wantPullSecret)
	}

	cj := byKindName["cronjob/cleanup"]
	cjSpec := getMap(cj, "spec")
	if suspend, ok := cjSpec["suspend"].(bool); !ok || suspend {
		t.Fatalf("expected cronjob spec.suspend=false by default, got %#v", cjSpec["suspend"])
	}
	cjPodLabels := getMap(getMap(getMap(getMap(getMap(cjSpec, "jobTemplate"), "spec"), "template"), "metadata"), "labels")
	if stringField(cjPodLabels, k8sLabelProject) != "demo-app" {
		t.Fatalf("cronjob pod template labels = %+v", cjPodLabels)
	}

	envSecret, ok := byKindName["secret/demo-app-env"]
	if !ok {
		t.Fatalf("missing managed secret/demo-app-env")
	}
	sdata := getMap(envSecret, "stringData")
	if stringField(sdata, "APP_ENV") != "production" || stringField(sdata, "DB_PASS") != "s3cr3t" {
		t.Fatalf("expected merged env+secrets in secret/demo-app-env stringData, got %+v", sdata)
	}
	if _, hasCM := byKindName["configmap/demo-app-env"]; hasCM {
		t.Fatalf("did not expect managed configmap/demo-app-env")
	}
}

func TestPrepareK8sManifestsGuards(t *testing.T) {
	// Rejects cluster-scoped resource.
	_, err := prepareK8sManifests(ReleaseRequest{
		ProjectName: "demo",
		Seq:         1,
		ManifestYAML: `
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata:
  name: evil
`,
	})
	if err == nil || !strings.Contains(err.Error(), "cluster-scoped") {
		t.Fatalf("expected cluster-scoped rejection, got %v", err)
	}

	// Rejects mismatched namespace.
	_, err = prepareK8sManifests(ReleaseRequest{
		ProjectName:  "demo",
		Seq:          1,
		K8sNamespace: "prod",
		ManifestYAML: `
apiVersion: v1
kind: Service
metadata:
  name: web
  namespace: kube-system
`,
	})
	if err == nil || !strings.Contains(err.Error(), "targets namespace") {
		t.Fatalf("expected namespace mismatch rejection, got %v", err)
	}

	// Rejects empty manifest.
	_, err = prepareK8sManifests(ReleaseRequest{
		ProjectName:  "demo",
		Seq:          1,
		ManifestYAML: "# only comments\n---\n",
	})
	if err == nil {
		t.Fatalf("expected empty manifest rejection")
	}

	// Rejects v1 List and typed *List wrappers that could smuggle cluster-scoped or cross-namespace objects.
	for _, listManifest := range []string{
		"apiVersion: v1\nkind: List\nmetadata:\n  name: wrap\nitems:\n  - apiVersion: rbac.authorization.k8s.io/v1\n    kind: ClusterRoleBinding\n    metadata:\n      name: backdoor\n",
		"apiVersion: rbac.authorization.k8s.io/v1\nkind: ClusterRoleBindingList\nmetadata:\n  name: wrap\nitems: []\n",
	} {
		_, err = prepareK8sManifests(ReleaseRequest{
			ProjectName:  "demo",
			Seq:          1,
			ManifestYAML: listManifest,
		})
		if err == nil || !strings.Contains(err.Error(), "not allowed") {
			t.Fatalf("expected List wrapper rejection, got %v", err)
		}
	}

	// Rejects top-level items list wrappers even when kind does not end in List.
	_, err = prepareK8sManifests(ReleaseRequest{
		ProjectName: "demo",
		Seq:         1,
		ManifestYAML: `
apiVersion: v1
kind: ConfigMap
metadata:
  name: sneaky
items:
  - apiVersion: rbac.authorization.k8s.io/v1
    kind: ClusterRoleBinding
`,
	})
	if err == nil || !strings.Contains(err.Error(), "items") {
		t.Fatalf("expected top-level items rejection, got %v", err)
	}

	// Rejects newly covered cluster-scoped kinds such as ValidatingAdmissionPolicy.
	_, err = prepareK8sManifests(ReleaseRequest{
		ProjectName: "demo",
		Seq:         1,
		ManifestYAML: `
apiVersion: admissionregistration.k8s.io/v1
kind: ValidatingAdmissionPolicy
metadata:
  name: bypass
`,
	})
	if err == nil || !strings.Contains(err.Error(), "cluster-scoped") {
		t.Fatalf("expected ValidatingAdmissionPolicy rejection, got %v", err)
	}
}

func TestBuildK8sLogArgs(t *testing.T) {
	// Default Follow=nil + duration Since => -f and --since=10m.
	args := buildK8sLogArgs(LogRequest{ProjectName: "demo", K8sNamespace: "prod", Tail: 100, Since: "10m"})
	if !slices.Contains(args, "-f") || !slices.Contains(args, "--since=10m") || !slices.Contains(args, "--all-containers=true") {
		t.Fatalf("unexpected k8s log args (duration): %v", args)
	}

	// Follow=false + RFC3339 Since + specific pod => no -f, uses --since-time and -- before pod name.
	noFollow := false
	ts := "2026-12-28T01:00:00Z"
	args = buildK8sLogArgs(LogRequest{ProjectName: "demo", Service: "demo-pod-1", Follow: &noFollow, Since: ts})
	if slices.Contains(args, "-f") || !slices.Contains(args, "--since-time="+ts) || args[len(args)-2] != "--" || args[len(args)-1] != "demo-pod-1" {
		t.Fatalf("unexpected k8s log args (rfc3339): %v", args)
	}

	// Reject option-like service, namespace, project name, and since values.
	exec := NewK8sExecutor()
	if err := exec.StreamLogs(t.Context(), LogRequest{ProjectName: "demo", Service: "--namespace=kube-system"}, nil); err == nil {
		t.Fatalf("expected k8s StreamLogs to reject flag-like service")
	}
	if err := exec.StreamLogs(t.Context(), LogRequest{ProjectName: "demo", K8sNamespace: "--all-namespaces"}, nil); err == nil {
		t.Fatalf("expected k8s StreamLogs to reject invalid namespace")
	}
}
