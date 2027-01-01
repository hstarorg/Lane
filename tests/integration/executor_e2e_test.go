package integration_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hstarorg/lane/internal/crypto"
	"github.com/hstarorg/lane/internal/db"
	"github.com/hstarorg/lane/internal/feature/auth"
	"github.com/hstarorg/lane/internal/feature/project"
	"github.com/hstarorg/lane/internal/feature/registry"
	"github.com/hstarorg/lane/internal/feature/release"
	"github.com/hstarorg/lane/internal/feature/target"
	"github.com/hstarorg/lane/internal/provider"
	"github.com/hstarorg/lane/internal/server"
)

type fakeRuntimeEnv struct {
	binDir          string
	stateDir        string
	dockerCmdLog    string
	dockerCfgDump   string
	kubectlCmdLog   string
	kubectlStdinLog string
}

// installFakeRuntimeCLIs places lightweight fake `docker` and `kubectl` shims
// ahead of PATH so full-stack integration tests exercise real ComposeExecutor,
// K8sExecutor, registry config/secret injection, and runtime probing offline.
func installFakeRuntimeCLIs(t *testing.T) fakeRuntimeEnv {
	t.Helper()
	root := t.TempDir()
	env := fakeRuntimeEnv{
		binDir:          filepath.Join(root, "bin"),
		stateDir:        filepath.Join(root, "state"),
		dockerCmdLog:    filepath.Join(root, "state", "docker.log"),
		dockerCfgDump:   filepath.Join(root, "state", "docker-config.json"),
		kubectlCmdLog:   filepath.Join(root, "state", "kubectl.log"),
		kubectlStdinLog: filepath.Join(root, "state", "kubectl-stdin.yaml"),
	}
	if err := os.MkdirAll(env.binDir, 0o755); err != nil {
		t.Fatalf("mkdir fake bin: %v", err)
	}
	if err := os.MkdirAll(env.stateDir, 0o755); err != nil {
		t.Fatalf("mkdir fake state: %v", err)
	}

	fakeDocker := fmt.Sprintf(`#!/bin/sh
set -eu
echo "$*" >> %q

if [ "${1:-}" = "info" ]; then
  printf '27.3.1\tfake-docker-host\n'
  exit 0
fi

if [ "${1:-}" = "compose" ]; then
  shift
  case " $* " in
    *" version --short "*)
      echo "v2.29.0"
      exit 0
      ;;
    *" version "*)
      echo "Docker Compose version v2.29.0"
      exit 0
      ;;
    *" config --quiet "*)
      if [ "${FAKE_DOCKER_FAIL:-}" = "config" ]; then
        echo "invalid compose syntax" >&2
        exit 1
      fi
      exit 0
      ;;
    *" pull "*)
      if [ -n "${DOCKER_CONFIG:-}" ] && [ -f "$DOCKER_CONFIG/config.json" ]; then
        cp "$DOCKER_CONFIG/config.json" %q
      fi
      echo "Pulling app with token ${FAKE_LEAK_TOKEN:-none}"
      echo "Pulled app successfully"
      exit 0
      ;;
    *" up -d "*)
      echo "Container app-1 Started"
      exit 0
      ;;
    *" ps --all --format json "*)
      if [ "${FAKE_DOCKER_PS_STATE:-running}" = "unhealthy" ]; then
        echo '{"Name":"demo-app-1","Service":"app","Image":"nginx:alpine","State":"running","Health":"unhealthy","Status":"Up 3 seconds (unhealthy)","Publishers":[]}'
      elif [ "${FAKE_DOCKER_PS_STATE:-running}" = "with_init" ]; then
        echo '{"Name":"demo-app-1","Service":"app","Image":"nginx:alpine","State":"running","Health":"healthy","Status":"Up 5 seconds (healthy)","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"}]}'
        echo '{"Name":"demo-migrate-1","Service":"migrate","Image":"nginx:alpine","State":"exited","Health":"","Status":"Exited (0) 2 seconds ago","Publishers":[]}'
      else
        echo '{"Name":"demo-app-1","Service":"app","Image":"nginx:alpine","State":"running","Health":"healthy","Status":"Up 5 seconds (healthy)","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"}]}'
      fi
      exit 0
      ;;
    *" logs "*)
      echo "2026-12-28T00:00:01Z app-1 | listening secret=${FAKE_LEAK_SECRET:-none}"
      exit 0
      ;;
    *" start "*|*" stop "*|*" restart "*|*" down "*)
      exit 0
      ;;
  esac
fi

echo "unexpected fake docker args: $*" >&2
exit 1
`, env.dockerCmdLog, env.dockerCfgDump)

	fakeKubectl := fmt.Sprintf(`#!/bin/sh
set -eu
echo "$*" >> %q

case "${1:-}" in
  config)
    echo "fake-k8s-ctx"
    exit 0
    ;;
  get)
    shift
    case "${1:-}" in
      namespace)
        ns="${2:-default}"
        marker=%q"/ns-${ns}"
        if [ -f "$marker" ]; then
          printf 'NAME   STATUS   AGE\n%%s   Active   1m\n' "$ns"
          exit 0
        fi
        echo "Error from server (NotFound): namespaces \"$ns\" not found" >&2
        exit 1
        ;;
      pods)
        case " $* " in
          *" -o json "*)
            cat <<'JSON'
{"items":[{"metadata":{"name":"web-abc12","labels":{"app":"web"}},"spec":{"containers":[{"name":"web","image":"registry.k8s.local/web:1.0","ports":[{"containerPort":8080,"protocol":"TCP"}]}]},"status":{"phase":"Running","containerStatuses":[{"ready":true}]}}]}
JSON
            exit 0
            ;;
          *)
            echo "NAME        READY   STATUS    RESTARTS   AGE"
            echo "web-abc12   1/1     Running   0          5s"
            exit 0
            ;;
        esac
        ;;
      svc)
        cat <<'JSON'
{"items":[{"spec":{"ports":[{"port":80,"nodePort":30080,"protocol":"TCP"}]}}]}
JSON
        exit 0
        ;;
      cronjob)
        [ "${FAKE_FAIL_LIST:-}" != 1 ] || exit 1
        echo "cronjob.batch/nightly"
        exit 0
        ;;
      events)
        echo "LAST SEEN   TYPE      REASON    OBJECT         MESSAGE"
        echo "2s          Warning   BackOff   pod/web-abc12  Back-off restarting failed container"
        exit 0
        ;;
    esac
    ;;
  create)
    if [ "${2:-}" = "namespace" ]; then
      ns="${3:-default}"
      touch %q"/ns-${ns}"
      if [ "${FAKE_KUBECTL_NS_RACE:-}" = "1" ]; then
        echo "Error from server (AlreadyExists): namespaces \"$ns\" already exists" >&2
        exit 1
      fi
      echo "namespace/$ns created"
      exit 0
    fi
    ;;
  apply)
    body="$(cat)"
    printf '=== APPLY %%s ===\n%%s\n' "$*" "$body" >> %q
    echo "deployment.apps/web configured"
    exit 0
    ;;
  delete)
    case ",$2," in
      *,role,*|*,rolebinding,*) echo "Forbidden: cannot list RBAC resources" >&2; exit 1 ;;
    esac
    echo "No resources found"
    exit 0
    ;;
  wait)
    echo "timed out waiting for condition" >&2
    exit 1
    ;;
  rollout)
    if [ "${2:-}" = "status" ]; then
      if [ "${FAKE_KUBECTL_FAIL_ROLLOUT:-}" = "1" ]; then
        echo "error: deployment \"web\" exceeded its progress deadline" >&2
        exit 1
      fi
      echo "deployment \"web\" successfully rolled out"
      exit 0
    fi
    if [ "${2:-}" = "restart" ]; then
      echo "deployment.apps/web restarted"
      exit 0
    fi
    ;;
  scale)
    echo "deployment.apps/web scaled"
    exit 0
    ;;
  patch)
    echo "cronjob.batch/nightly patched"
    exit 0
    ;;
  logs)
    echo "2026-12-28T00:00:02Z [pod/web-abc12/web] ready secret=${FAKE_K8S_SECRET:-none}"
    exit 0
    ;;
esac

echo "unexpected fake kubectl args: $*" >&2
exit 1
`, env.kubectlCmdLog, env.stateDir, env.stateDir, env.kubectlStdinLog)

	if err := os.WriteFile(filepath.Join(env.binDir, "docker"), []byte(fakeDocker), 0o755); err != nil {
		t.Fatalf("write fake docker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(env.binDir, "kubectl"), []byte(fakeKubectl), 0o755); err != nil {
		t.Fatalf("write fake kubectl: %v", err)
	}

	t.Setenv("PATH", env.binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return env
}

func waitForReleaseTerminal(t *testing.T, srv http.Handler, cookie *http.Cookie, releaseID int64) release.ReleaseView {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		rec := doJSON(srv, http.MethodGet, fmt.Sprintf("/api/v1/releases/%d", releaseID), nil, cookie, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /releases/%d = %d %s", releaseID, rec.Code, rec.Body.String())
		}
		var out struct {
			Release release.ReleaseView `json:"release"`
		}
		decodeJSON(t, rec, &out)
		switch out.Release.Status {
		case db.ReleaseStatusSucceeded, db.ReleaseStatusFailed, db.ReleaseStatusCanceled:
			return out.Release
		}
		time.Sleep(40 * time.Millisecond)
	}
	t.Fatalf("release %d did not reach terminal status in time", releaseID)
	return release.ReleaseView{}
}

func TestFullStackLocalComposeExecutorFlow(t *testing.T) {
	fake := installFakeRuntimeCLIs(t)
	t.Setenv("FAKE_LEAK_TOKEN", "reg-top-secret-pw")
	t.Setenv("FAKE_LEAK_SECRET", "compose-app-secret-42")
	// Isolate host DOCKER_CONFIG so PrepareTempDockerConfig does not touch developer home config.
	t.Setenv("DOCKER_CONFIG", filepath.Join(fake.stateDir, "empty-docker-cfg"))

	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	secretKey, err := crypto.LoadOrCreateSecretKey("compose-e2e-secret", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	workDir := filepath.Join(t.TempDir(), "projects")
	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	composeExec := provider.NewComposeExecutor(workDir)
	k8sExec := provider.NewK8sExecutor()
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-compose-exec")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	registrySvc := registry.NewService(database, secretKey)
	projectSvc := project.NewService(database, secretKey, locker, hub, composeExec, k8sExec)
	releaseSvc := release.NewService(database, secretKey, locker, hub, composeExec, k8sExec, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	registry.RegisterRoutes(api, registrySvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	// 1. Auto-probe local targets using fake docker CLI, and verify agent environment probe.
	if err := targetSvc.EnsureLocalTargets(ctx); err != nil {
		t.Fatalf("EnsureLocalTargets: %v", err)
	}
	probeInfo, caps := provider.ProbeAgentEnvironment(ctx, "test-ver", workDir, "")
	if probeInfo.Hostname != "fake-docker-host" || len(caps) != 2 {
		t.Fatalf("unexpected ProbeAgentEnvironment: info=%+v caps=%v", probeInfo, caps)
	}

	// 2. Owner setup + verify auto-probed local-docker target.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "admin",
		"password": "compose-password-1",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d %s", rec.Code, rec.Body.String())
	}
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	rec = doJSON(srv, http.MethodGet, "/api/v1/targets", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list targets = %d %s", rec.Code, rec.Body.String())
	}
	var targetsResp struct {
		Targets []target.TargetView `json:"targets"`
	}
	decodeJSON(t, rec, &targetsResp)
	var localDockerID int64
	for _, tg := range targetsResp.Targets {
		if tg.Name == "local-docker" && tg.Status == "online" {
			localDockerID = tg.ID
		}
	}
	if localDockerID == 0 {
		t.Fatalf("expected online local-docker target, got %+v", targetsResp.Targets)
	}

	// 3. Configure a private registry so Compose pull/apply injects temp DOCKER_CONFIG.
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]any{
		"server":   "ghcr.io",
		"username": "ci-robot",
		"password": "reg-top-secret-pw",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create registry = %d %s", rec.Code, rec.Body.String())
	}

	// 4. Create Compose project with template vars and secret.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name":  "Fake Compose App",
		"target_type":   "docker_compose",
		"target_id":     localDockerID,
		"manifest_yaml": "services:\n  app:\n    image: $REGISTRY/org/app:${TAG:-latest}\n",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create project = %d %s", rec.Code, rec.Body.String())
	}
	var projResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &projResp)
	projName := projResp.Project.Name

	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+projName, map[string]any{
		"env_vars":    map[string]string{"TAG": "v1.2.3", "REGISTRY": "ghcr.io"},
		"secrets_set": map[string]string{"APP_SECRET": "compose-app-secret-42"},
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch project = %d %s", rec.Code, rec.Body.String())
	}

	// 5. Trigger real 5-step ComposeExecutor release (with clean Exited(0) one-shot init container).
	t.Setenv("FAKE_DOCKER_PS_STATE", "with_init")
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projName+"/releases", map[string]string{
		"version": "1.2.3",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create release = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	doneRel := waitForReleaseTerminal(t, srv, cookie, relResp.Release.ID)
	if doneRel.Status != db.ReleaseStatusSucceeded {
		t.Fatalf("expected succeeded compose release, got %s (%s) steps=%+v", doneRel.Status, doneRel.ErrorMessage, doneRel.Steps)
	}

	// Verify rendered compose.yaml, .env, DOCKER_CONFIG injection, and log redaction.
	writtenCompose, err := os.ReadFile(filepath.Join(workDir, projName, "compose.yaml"))
	if err != nil || !strings.Contains(string(writtenCompose), "$REGISTRY/org/app:v1.2.3") {
		t.Fatalf("expected rendered compose.yaml, err=%v content=%q", err, string(writtenCompose))
	}
	if dotEnv, err := os.ReadFile(filepath.Join(workDir, projName, ".env")); err != nil || !strings.Contains(string(dotEnv), "TAG=v1.2.3") {
		t.Fatalf("expected .env file, err=%v content=%q", err, string(dotEnv))
	}
	cfgDump, err := os.ReadFile(fake.dockerCfgDump)
	if err != nil {
		t.Fatalf("expected fake docker to observe DOCKER_CONFIG/config.json: %v", err)
	}
	wantAuth := base64.StdEncoding.EncodeToString([]byte("ci-robot:reg-top-secret-pw"))
	if !strings.Contains(string(cfgDump), "ghcr.io") || !strings.Contains(string(cfgDump), wantAuth) {
		t.Fatalf("DOCKER_CONFIG missing expected ghcr.io auth: %s", string(cfgDump))
	}
	for _, st := range doneRel.Steps {
		if strings.Contains(st.LogText, "reg-top-secret-pw") || strings.Contains(st.LogText, "compose-app-secret-42") {
			t.Fatalf("step %s leaked secret in logs: %s", st.StepKey, st.LogText)
		}
	}

	// 6. Inspect runtime services via real ComposeExecutor.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projName+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /runtime = %d %s", rec.Code, rec.Body.String())
	}
	var rtResp struct {
		Services []provider.ServiceRuntime `json:"services"`
	}
	decodeJSON(t, rec, &rtResp)
	if len(rtResp.Services) != 2 || rtResp.Services[0].Health != "healthy" || len(rtResp.Services[0].Ports) != 1 || rtResp.Services[0].Ports[0].PublishedPort != 8080 {
		t.Fatalf("unexpected compose runtime services: %+v", rtResp.Services)
	}

	// 7. Stream logs via real ComposeExecutor and verify secret redaction.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projName+"/logs/stream?service=app&tail=50&follow=false&since=5m", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /logs/stream = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "listening secret=***") || strings.Contains(rec.Body.String(), "compose-app-secret-42") {
		t.Fatalf("compose log stream did not redact secret: %s", rec.Body.String())
	}

	// 8. Exercise restart, stop, start, down actions via real ComposeExecutor.
	for _, act := range []string{"restart", "stop", "start", "down"} {
		rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projName+"/actions/"+act, nil, cookie, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST /actions/%s = %d %s", act, rec.Code, rec.Body.String())
		}
	}

	// 9. Trigger unhealthy verify failure -> exercises dumpFailureLogs + failed status.
	t.Setenv("FAKE_DOCKER_PS_STATE", "unhealthy")
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projName+"/releases", map[string]string{
		"version": "1.2.4",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failing release = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &relResp)
	failedRel := waitForReleaseTerminal(t, srv, cookie, relResp.Release.ID)
	if failedRel.Status != db.ReleaseStatusFailed {
		t.Fatalf("expected failed compose release on unhealthy container, got %s", failedRel.Status)
	}

	// 10. Trigger prepare config validation failure -> trailing steps marked skipped.
	t.Setenv("FAKE_DOCKER_FAIL", "config")
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projName+"/releases", map[string]string{
		"version": "1.2.5",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create config-fail release = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &relResp)
	cfgFailRel := waitForReleaseTerminal(t, srv, cookie, relResp.Release.ID)
	if cfgFailRel.Status != db.ReleaseStatusFailed {
		t.Fatalf("expected failed release on compose config error, got %s", cfgFailRel.Status)
	}
	if len(cfgFailRel.Steps) < 5 || cfgFailRel.Steps[1].Status != db.StepStatusFailed || cfgFailRel.Steps[4].Status != db.StepStatusSkipped {
		t.Fatalf("expected prepare=failed and verify=skipped, got %+v", cfgFailRel.Steps)
	}
}

func TestFullStackK8sExecutorAndAgentFlow(t *testing.T) {
	fake := installFakeRuntimeCLIs(t)
	t.Setenv("FAKE_K8S_SECRET", "k8s-app-secret-99")

	ctx := context.Background()
	database, err := db.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open memory db: %v", err)
	}
	t.Cleanup(func() { _ = database.Close() })

	secretKey, err := crypto.LoadOrCreateSecretKey("k8s-e2e-secret", "")
	if err != nil {
		t.Fatalf("secret key: %v", err)
	}

	hub := provider.NewAgentHub()
	locker := provider.NewProjectLocker()
	composeExec := provider.NewComposeExecutor(filepath.Join(t.TempDir(), "local-projects"))
	k8sExec := provider.NewK8sExecutor()
	logStream := release.NewLiveLogStream()

	srv := server.New(database, nil, "test-k8s-exec")
	api := srv.Group("/api/v1")

	authSvc := auth.NewService(database)
	targetSvc := target.NewService(database, secretKey, hub)
	registrySvc := registry.NewService(database, secretKey)
	projectSvc := project.NewService(database, secretKey, locker, hub, composeExec, k8sExec)
	releaseSvc := release.NewService(database, secretKey, locker, hub, composeExec, k8sExec, logStream)

	auth.RegisterRoutes(api, authSvc)
	target.RegisterRoutes(api, targetSvc, authSvc)
	registry.RegisterRoutes(api, registrySvc, authSvc)
	project.RegisterRoutes(api, projectSvc, authSvc)
	release.RegisterRoutes(api, releaseSvc, authSvc)

	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)

	// 1. Setup owner + create remote Kubernetes target.
	rec := doJSON(srv, http.MethodPost, "/api/v1/auth/setup", map[string]string{
		"username": "k8sadmin",
		"password": "k8s-password-1",
	}, nil, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup = %d %s", rec.Code, rec.Body.String())
	}
	cookie := findCookie(rec.Result().Cookies(), auth.SessionCookieName)

	rec = doJSON(srv, http.MethodPost, "/api/v1/targets", map[string]string{
		"name":        "k8s-fake-01",
		"target_type": "kubernetes",
		"server_url":  ts.URL,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create k8s target = %d %s", rec.Code, rec.Body.String())
	}
	var targetResp struct {
		Target target.TargetView `json:"target"`
		Token  string            `json:"token"`
	}
	decodeJSON(t, rec, &targetResp)

	// 2. Run one-shot CheckAgent against the live server before starting the long-poll agent.
	agentWorkDir := filepath.Join(t.TempDir(), "agent-work")
	if err := provider.CheckAgent(ctx, provider.AgentConfig{
		Token:    targetResp.Token,
		WorkDir:  agentWorkDir,
		Hostname: "k8s-agent-node",
		Version:  "test-agent",
	}); err != nil {
		t.Fatalf("CheckAgent failed: %v", err)
	}

	// 3. Start real outbound RunAgent and wait for it to register online.
	agentCtx, stopAgent := context.WithCancel(ctx)
	agentDone := make(chan error, 1)
	go func() {
		agentDone <- provider.RunAgent(agentCtx, provider.AgentConfig{
			Token:    targetResp.Token,
			WorkDir:  agentWorkDir,
			Hostname: "k8s-agent-node",
			Version:  "test-agent",
		})
	}()
	t.Cleanup(func() {
		stopAgent()
		<-agentDone
	})

	deadline := time.Now().Add(10 * time.Second)
	for !hub.IsOnline(targetResp.Target.ID) {
		if time.Now().After(deadline) {
			t.Fatal("k8s agent did not come online in time")
		}
		time.Sleep(30 * time.Millisecond)
	}

	// 4. Add private registry + create K8s project with Deployment, Service, CronJob.
	rec = doJSON(srv, http.MethodPost, "/api/v1/registries", map[string]any{
		"server":   "registry.k8s.local",
		"username": "k8s-bot",
		"password": "k8s-reg-secret-pw",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create k8s registry = %d %s", rec.Code, rec.Body.String())
	}

	// Simulate concurrent namespace AlreadyExists race on first apply.
	t.Setenv("FAKE_KUBECTL_NS_RACE", "1")

	k8sManifest := `apiVersion: v1
kind: ServiceAccount
metadata:
  name: web
---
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
      imagePullSecrets:
        - name: custom-pull-secret
      containers:
        - name: web
          image: registry.k8s.local/web:1.0
          ports:
            - containerPort: 8080
---
apiVersion: v1
kind: Service
metadata:
  name: web
spec:
  ports:
    - port: 80
      targetPort: 8080
---
apiVersion: batch/v1
kind: CronJob
metadata:
  name: nightly
spec:
  schedule: "0 2 * * *"
  jobTemplate:
    spec:
      template:
        spec:
          restartPolicy: OnFailure
          containers:
            - name: job
              image: registry.k8s.local/web:1.0
`
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects", map[string]any{
		"display_name":  "Fake K8s Service",
		"target_type":   "kubernetes",
		"target_id":     targetResp.Target.ID,
		"k8s_namespace": "demo-ns",
		"manifest_yaml": k8sManifest,
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create k8s project = %d %s", rec.Code, rec.Body.String())
	}
	var projResp struct {
		Project project.ProjectView `json:"project"`
	}
	decodeJSON(t, rec, &projResp)
	projName := projResp.Project.Name

	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+projName, map[string]any{
		"env_vars":    map[string]string{"APP_MODE": "k8s"},
		"secrets_set": map[string]string{"K8S_SECRET": "k8s-app-secret-99"},
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("patch k8s project = %d %s", rec.Code, rec.Body.String())
	}

	// 5. Run 5-step K8s release over the remote Agent tunnel using real K8sExecutor.
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projName+"/releases", map[string]string{
		"version": "1.0.0",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create k8s release = %d %s", rec.Code, rec.Body.String())
	}
	var relResp struct {
		Release release.ReleaseView `json:"release"`
	}
	decodeJSON(t, rec, &relResp)

	doneRel := waitForReleaseTerminal(t, srv, cookie, relResp.Release.ID)
	if doneRel.Status != db.ReleaseStatusSucceeded {
		t.Fatalf("expected succeeded k8s release, got %s (%s) steps=%+v", doneRel.Status, doneRel.ErrorMessage, doneRel.Steps)
	}

	// Verify namespace creation, lane-registry-auth Secret sync, and managed env Secret labels.
	stdinDump, err := os.ReadFile(fake.kubectlStdinLog)
	if err != nil {
		t.Fatalf("read kubectl stdin capture: %v", err)
	}
	for _, want := range []string{
		provider.K8sProjectRegistrySecretName(projName),
		"custom-pull-secret",
		"kubernetes.io/dockerconfigjson",
		"lane.io/project: " + projName,
		"name: " + projName + "-env",
		"kind: Secret",
		"APP_MODE: k8s",
	} {
		if !strings.Contains(string(stdinDump), want) {
			t.Fatalf("kubectl apply payload missing %q", want)
		}
	}
	cmdLog, _ := os.ReadFile(fake.kubectlCmdLog)
	if !strings.Contains(string(cmdLog), "create namespace demo-ns") {
		t.Fatalf("expected auto namespace creation, kubectl log:\n%s", string(cmdLog))
	}
	if strings.Contains(string(cmdLog), ",serviceaccount") {
		t.Fatal("first release requested cleanup permissions for a new ServiceAccount")
	}
	if kinds, err := release.K8sCleanupKinds(ctx, database, projResp.Project.ID, targetResp.Target.ID, "other-ns"); err != nil || len(kinds) != 0 {
		t.Fatalf("cleanup crossed namespace boundary: %v, %v", kinds, err)
	}

	// 6. Inspect K8s runtime (PodList + ServiceList NodePort parsing) via Agent tunnel.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projName+"/runtime", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET k8s /runtime = %d %s", rec.Code, rec.Body.String())
	}
	var rtResp struct {
		Services []provider.ServiceRuntime `json:"services"`
	}
	decodeJSON(t, rec, &rtResp)
	if len(rtResp.Services) != 1 || rtResp.Services[0].Name != "web" || rtResp.Services[0].Health != "healthy" || len(rtResp.Services[0].Ports) != 1 || rtResp.Services[0].Ports[0].PublishedPort != 30080 {
		t.Fatalf("unexpected k8s runtime services: %+v", rtResp.Services)
	}

	// 7. Stream K8s pod logs over Agent tunnel and verify secret redaction.
	rec = doJSON(srv, http.MethodGet, "/api/v1/projects/"+projName+"/logs/stream?tail=20&follow=false&since=2026-01-01T00:00:00Z", nil, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET k8s /logs/stream = %d %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "ready secret=***") || strings.Contains(rec.Body.String(), "k8s-app-secret-99") {
		t.Fatalf("k8s log stream did not redact secret: %s", rec.Body.String())
	}

	// Down must use the deployed snapshot even if the draft has removed a resource.
	_, nextManifest, _ := strings.Cut(k8sManifest, "---\n")
	rec = doJSON(srv, http.MethodPatch, "/api/v1/projects/"+projName, map[string]any{
		"manifest_yaml": nextManifest,
	}, cookie, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("edit k8s manifest = %d %s", rec.Code, rec.Body.String())
	}

	// 8. Exercise K8s actions over Agent tunnel: restart, stop (scale + cronjob suspend), down.
	for _, act := range []string{"restart", "stop", "down"} {
		rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projName+"/actions/"+act, nil, cookie, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("POST k8s /actions/%s = %d %s", act, rec.Code, rec.Body.String())
		}
	}
	cmdLog, _ = os.ReadFile(fake.kubectlCmdLog)
	for _, want := range []string{
		"rollout restart",
		"scale deployment,statefulset --replicas=0",
		"patch cronjob.batch/nightly",
		"delete deployment,statefulset,daemonset",
		",serviceaccount -n demo-ns",
	} {
		if !strings.Contains(string(cmdLog), want) {
			t.Fatalf("kubectl log missing %q:\n%s", want, string(cmdLog))
		}
	}

	// 9. Trigger failing K8s rollout -> exercises dumpVerifyDiagnostics (events + pod logs).
	t.Setenv("FAKE_KUBECTL_FAIL_ROLLOUT", "1")
	rec = doJSON(srv, http.MethodPost, "/api/v1/projects/"+projName+"/releases", map[string]string{
		"version": "1.0.1",
	}, cookie, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create failing k8s release = %d %s", rec.Code, rec.Body.String())
	}
	decodeJSON(t, rec, &relResp)
	failedRel := waitForReleaseTerminal(t, srv, cookie, relResp.Release.ID)
	if failedRel.Status != db.ReleaseStatusFailed {
		t.Fatalf("expected failed k8s release on rollout timeout, got %s", failedRel.Status)
	}
	cmdLog, _ = os.ReadFile(fake.kubectlCmdLog)
	if !strings.Contains(string(cmdLog), "get events -n demo-ns") {
		t.Fatalf("expected dumpVerifyDiagnostics to fetch events, kubectl log:\n%s", string(cmdLog))
	}
	if strings.Count(string(cmdLog), ",serviceaccount -n demo-ns") != 2 {
		t.Fatalf("expected both down and prune to include the previous ServiceAccount:\n%s", cmdLog)
	}
	if kinds, err := release.K8sCleanupKinds(ctx, database, projResp.Project.ID, targetResp.Target.ID, "demo-ns"); err != nil || len(kinds) != 0 {
		t.Fatalf("successful prune should retire the previous ServiceAccount even if verify failed: %v, %v", kinds, err)
	}
}

func TestK8sStandalonePodAndCronJobErrors(t *testing.T) {
	fake := installFakeRuntimeCLIs(t)
	exec := provider.NewK8sExecutor()
	req := provider.ReleaseRequest{ProjectName: "demo", K8sNamespace: "default", Seq: 3,
		ManifestYAML: "apiVersion: v1\nkind: Pod\nmetadata: {name: web}\nspec: {containers: [{name: web, image: nginx}]}"}
	if err := exec.RunStep(t.Context(), req, "apply", nil); err != nil {
		t.Fatal(err)
	}
	if err := exec.RunStep(t.Context(), req, "verify", nil); err == nil {
		t.Fatal("standalone pod readiness timeout was ignored")
	}
	t.Setenv("FAKE_FAIL_LIST", "1")
	action := provider.ActionRequest{ProjectName: "demo", K8sNamespace: "default", Action: provider.ActionStop}
	if err := exec.RunAction(t.Context(), action); err == nil {
		t.Fatal("cronjob lookup failure was ignored")
	}
	action.Action = provider.ActionDown
	action.CleanupKinds = []string{"pod", "persistentvolumeclaim"}
	if err := exec.RunAction(t.Context(), action); err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(fake.kubectlCmdLog)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"wait --for=condition=Ready pod/web", ",pod -n default", "lane.io/managed-by=lane,lane.io/release-seq,lane.io/release-seq!=3"} {
		if !strings.Contains(string(log), want) || strings.Contains(string(log), "persistentvolumeclaim") {
			t.Fatalf("unexpected kubectl operations, want %s: %s", want, log)
		}
	}
}
