package provider

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseComposePSJSON(t *testing.T) {
	ndjson := []byte(`
{"Name":"prj-abc12345-api-1","Service":"api","Image":"nginx:1.27-alpine","State":"running","Health":"healthy","Status":"Up 10 minutes (healthy)","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"},{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"},{"URL":"::","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"}]}
{"Name":"prj-abc12345-redis-1","Service":"redis","Image":"redis:7.4-alpine","State":"running","Health":"","Status":"Up 10 minutes","Publishers":[{"URL":"","TargetPort":6379,"PublishedPort":0,"Protocol":"tcp"}]}
`)
	services, err := ParseComposePSJSON(ndjson)
	if err != nil {
		t.Fatalf("ParseComposePSJSON ndjson: %v", err)
	}
	if len(services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(services))
	}
	if services[0].Name != "api" || services[0].Health != "healthy" || len(services[0].Ports) != 2 {
		t.Fatalf("expected both ipv4 and ipv6 api ports, got %+v", services[0])
	}
	if services[0].Ports[0].HostIP != "0.0.0.0" || services[0].Ports[0].PublishedPort != 8080 || services[0].Ports[0].TargetPort != 80 {
		t.Fatalf("unexpected ipv4 port mapping: %+v", services[0].Ports[0])
	}
	if services[0].Ports[1].HostIP != "::" || services[0].Ports[1].PublishedPort != 8080 || services[0].Ports[1].TargetPort != 80 {
		t.Fatalf("unexpected ipv6 port mapping: %+v", services[0].Ports[1])
	}

	arr := []byte(`[{"Name":"c1","Service":"web","Image":"caddy:2","State":"exited","Status":"Exited (0) 2m ago","Publishers":[]}]`)
	services, err = ParseComposePSJSON(arr)
	if err != nil || len(services) != 1 || services[0].Name != "web" {
		t.Fatalf("ParseComposePSJSON array = %+v, err=%v", services, err)
	}
}

func TestFormatDotEnvEscaping(t *testing.T) {
	got := formatDotEnv(map[string]string{
		"SIMPLE":  "https://example.com:8443/v1",
		"SPACED":  "hello world # not comment",
		"SECRET":  `p@ss$word"slash\end`,
		"MULTILN": "line1\nline2",
		"EMPTY":   "",
	})
	want := strings.Join([]string{
		`EMPTY=""`,
		`MULTILN="line1\nline2"`,
		`SECRET="p@ss$$word\"slash\\end"`,
		`SIMPLE=https://example.com:8443/v1`,
		`SPACED="hello world # not comment"`,
		"",
	}, "\n")
	if got != want {
		t.Fatalf("formatDotEnv mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestEvaluateComposeReadiness(t *testing.T) {
	// Running + healthy + clean one-shot migration exit 0 => ready.
	ready, failed, pending := evaluateComposeReadiness([]ServiceRuntime{
		{Name: "api", State: "running", Health: "healthy", StatusText: "Up 5s (healthy)"},
		{Name: "redis", State: "running", Health: "", StatusText: "Up 5s"},
		{Name: "migrate", State: "exited", StatusText: "Exited (0) 2s ago"},
	})
	if !ready || len(failed) != 0 || len(pending) != 0 {
		t.Fatalf("expected ready, got ready=%v failed=%+v pending=%+v", ready, failed, pending)
	}

	// Health starting => pending, not failed.
	ready, failed, pending = evaluateComposeReadiness([]ServiceRuntime{
		{Name: "api", State: "running", Health: "starting", StatusText: "Up 2s (health: starting)"},
	})
	if ready || len(failed) != 0 || len(pending) != 1 {
		t.Fatalf("expected 1 pending, got ready=%v failed=%+v pending=%+v", ready, failed, pending)
	}

	// Unhealthy or non-zero exit => failed immediately.
	ready, failed, pending = evaluateComposeReadiness([]ServiceRuntime{
		{Name: "api", State: "running", Health: "unhealthy", StatusText: "Up 30s (unhealthy)"},
		{Name: "worker", State: "exited", StatusText: "Exited (1) 1s ago"},
	})
	if ready || len(failed) != 2 || len(pending) != 0 {
		t.Fatalf("expected 2 failed, got ready=%v failed=%+v pending=%+v", ready, failed, pending)
	}
}

func TestValidateAndWriteProjectFiles(t *testing.T) {
	for _, bad := range []string{"", "/etc/passwd", "../secret", "a/../../escape", `conf\nginx.conf`, "compose.yaml", "Compose.YML", ".env"} {
		if _, err := validateProjectFilePath(bad); err == nil {
			t.Fatalf("expected path %q to be rejected", bad)
		}
	}

	dir := t.TempDir()
	cleaned, err := validateProjectFiles(map[string]string{
		"nginx.conf":        "server { listen 80; }",
		"conf/sub/app.yaml": "port: 8080\n",
	})
	if err != nil {
		t.Fatalf("validateProjectFiles: %v", err)
	}
	if err := writeProjectFiles(dir, cleaned); err != nil {
		t.Fatalf("writeProjectFiles: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "conf", "sub", "app.yaml"))
	if err != nil || string(raw) != "port: 8080\n" {
		t.Fatalf("unexpected written file: %q err=%v", string(raw), err)
	}

	// Symlink directory escape outside projectDir MUST be rejected.
	outsideDir := t.TempDir()
	if err := os.Symlink(outsideDir, filepath.Join(dir, "escape-link")); err != nil {
		t.Fatalf("create escape symlink: %v", err)
	}
	if err := writeProjectFiles(dir, map[string]string{"escape-link/pwned.txt": "boom"}); err == nil {
		t.Fatalf("expected symlink directory escape to be rejected")
	}
	if _, err := os.Stat(filepath.Join(outsideDir, "pwned.txt")); !os.IsNotExist(err) {
		t.Fatalf("file was written outside project directory through symlink")
	}

	// Intra-project symlink leaf targeting compose.yaml MUST also be rejected.
	if err := os.Symlink("compose.yaml", filepath.Join(dir, "alias.conf")); err != nil {
		t.Fatalf("create leaf symlink: %v", err)
	}
	if err := writeProjectFiles(dir, map[string]string{"alias.conf": "overwrite"}); err == nil {
		t.Fatalf("expected symlink leaf overwrite to be rejected")
	}

	// Untracked user volume data MUST be preserved while dropped managed files are pruned.
	if err := os.MkdirAll(filepath.Join(dir, "data"), 0o750); err != nil {
		t.Fatalf("mkdir data: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "data", "db.sqlite"), []byte("keep-me"), 0o600); err != nil {
		t.Fatalf("write user data: %v", err)
	}
	if err := writeProjectFiles(dir, map[string]string{"nginx.conf": "server { listen 8080; }"}); err != nil {
		t.Fatalf("second writeProjectFiles: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "conf", "sub", "app.yaml")); !os.IsNotExist(err) {
		t.Fatalf("expected dropped managed file conf/sub/app.yaml to be pruned")
	}
	if _, err := os.Stat(filepath.Join(dir, "conf")); !os.IsNotExist(err) {
		t.Fatalf("expected empty parent directory conf/ to be pruned")
	}
	if dataRaw, err := os.ReadFile(filepath.Join(dir, "data", "db.sqlite")); err != nil || string(dataRaw) != "keep-me" {
		t.Fatalf("untracked user data was altered or deleted: %q err=%v", string(dataRaw), err)
	}

	// Clearing all managed files removes remaining managed files and index, still keeping user data.
	if err := writeProjectFiles(dir, nil); err != nil {
		t.Fatalf("clear writeProjectFiles: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "nginx.conf")); !os.IsNotExist(err) {
		t.Fatalf("expected nginx.conf to be removed when Files cleared")
	}
	if _, err := os.Stat(filepath.Join(dir, managedFilesManifest)); !os.IsNotExist(err) {
		t.Fatalf("expected managed files index to be removed when Files cleared")
	}
	if _, err := os.Stat(filepath.Join(dir, "data", "db.sqlite")); err != nil {
		t.Fatalf("user data must remain intact: %v", err)
	}
}

func TestBuildComposeLogArgsAndSystemInfo(t *testing.T) {
	// Default Follow=nil => --follow included and -- precedes positional service.
	args := buildComposeLogArgs(LogRequest{ProjectName: "demo", Tail: 50, Service: "api", Since: "15m"})
	if !slices.Contains(args, "--follow") || !slices.Contains(args, "--since") || !slices.Contains(args, "15m") || args[len(args)-2] != "--" || args[len(args)-1] != "api" {
		t.Fatalf("unexpected default compose log args: %v", args)
	}

	// Option injection and traversal payloads are rejected at executor boundary.
	exec := NewComposeExecutor(t.TempDir())
	for _, badSvc := range []string{"--namespace=kube-system", "-f", "api --help", "../escape"} {
		if err := exec.StreamLogs(t.Context(), LogRequest{ProjectName: "demo", Service: badSvc}, nil); err == nil {
			t.Fatalf("expected StreamLogs to reject service %q", badSvc)
		}
	}
	if err := exec.StreamLogs(t.Context(), LogRequest{ProjectName: "../escape"}, nil); err == nil {
		t.Fatalf("expected StreamLogs to reject traversal project name")
	}
	if err := exec.StreamLogs(t.Context(), LogRequest{ProjectName: "demo", Since: "--all"}, nil); err == nil {
		t.Fatalf("expected StreamLogs to reject option-like Since")
	}

	noFollow := false
	args = buildComposeLogArgs(LogRequest{ProjectName: "demo", Tail: 50, Follow: &noFollow})
	if slices.Contains(args, "--follow") {
		t.Fatalf("expected --follow omitted when Follow=false: %v", args)
	}

	sys := CollectSystemInfo(t.TempDir(), "Docker 28.0")
	if sys.CPUs <= 0 || sys.OS == "" || sys.Arch == "" || sys.DiskTotalBytes == 0 {
		t.Fatalf("unexpected CollectSystemInfo: %+v", sys)
	}
}

func TestSanitizedChildEnvStripsLaneVars(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"HOME=/root",
		"LANE_AGENT_TOKEN=secret-token",
		"LANE_SECRET_KEY=master-key",
		"LANE_DB=postgres://user:pass@db/lane",
		"lane_custom=lower-case-leak",
		"DOCKER_HOST=unix:///var/run/docker.sock",
	}
	got := sanitizedChildEnv(base, []string{"DOCKER_CONFIG=/tmp/cfg"})
	for _, entry := range got {
		if strings.HasPrefix(strings.ToUpper(entry), "LANE_") {
			t.Fatalf("LANE_* env var leaked into child env: %q", entry)
		}
	}
	if !slices.Contains(got, "PATH=/usr/bin") || !slices.Contains(got, "DOCKER_HOST=unix:///var/run/docker.sock") || !slices.Contains(got, "DOCKER_CONFIG=/tmp/cfg") {
		t.Fatalf("expected non-LANE and extra env vars preserved, got %v", got)
	}
}

func TestParseDockerInfoOutput(t *testing.T) {
	ver, host := parseDockerInfoOutput("28.0.4\thk-vps-01\n")
	if ver != "28.0.4" || host != "hk-vps-01" {
		t.Fatalf("parseDockerInfoOutput = (%q, %q), want (28.0.4, hk-vps-01)", ver, host)
	}
	ver, host = parseDockerInfoOutput("27.5.0\n")
	if ver != "27.5.0" || host != "" {
		t.Fatalf("parseDockerInfoOutput without host = (%q, %q)", ver, host)
	}
}

func TestComposeExecutorResolvesRelativeWorkDir(t *testing.T) {
	t.Chdir(t.TempDir())
	exec := NewComposeExecutor("data/projects")
	dir := exec.projectDir("prj-demo")
	if !filepath.IsAbs(dir) {
		t.Fatalf("projectDir(%q) = %q, want absolute path", "prj-demo", dir)
	}
}
