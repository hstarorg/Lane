package provider

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeRegistryServer(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"scr.abcde.sh", "scr.abcde.sh", false},
		{"https://GHCR.IO/", "ghcr.io", false},
		{"http://registry.local:5000", "registry.local:5000", false},
		{"docker.io", DockerHubRegistryServer, false},
		{"https://registry-1.docker.io/v2/", DockerHubRegistryServer, false},
		{"index.docker.io/v1", DockerHubRegistryServer, false},
		{"", "", true},
		{"ghcr.io/org/repo", "", true},
		{"bad host", "", true},
	}
	for _, tc := range cases {
		got, err := NormalizeRegistryServer(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("NormalizeRegistryServer(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("NormalizeRegistryServer(%q) unexpected err: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeRegistryServer(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBuildDockerConfigJSONMergesHostAuthsAndStripsCredsStore(t *testing.T) {
	hostAuth := base64.StdEncoding.EncodeToString([]byte("hostuser:hostpass"))
	oldScrAuth := base64.StdEncoding.EncodeToString([]byte("old:old"))
	existing := []byte(`{
		"auths": {
			"harbor.internal": {"auth": "` + hostAuth + `"},
			"scr.abcde.sh": {"auth": "` + oldScrAuth + `"},
			"empty.example.com": {}
		},
		"credsStore": "desktop",
		"currentContext": "desktop-linux"
	}`)

	raw, err := BuildDockerConfigJSON(existing, []RegistryAuth{
		{Server: "scr.abcde.sh", Username: "lane-bot", Password: "new-secret"},
		{Server: "docker.io", Username: "dhuser", Password: "dh-token"},
	})
	if err != nil {
		t.Fatalf("BuildDockerConfigJSON: %v", err)
	}

	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, hasCredsStore := parsed["credsStore"]; hasCredsStore {
		t.Fatalf("credsStore must be omitted, got %s", string(raw))
	}
	if _, hasCtx := parsed["currentContext"]; hasCtx {
		t.Fatalf("currentContext must be omitted, got %s", string(raw))
	}

	auths := parsed["auths"].(map[string]any)
	if _, hasEmpty := auths["empty.example.com"]; hasEmpty {
		t.Fatalf("empty auth placeholder should be omitted")
	}
	if got := auths["harbor.internal"].(map[string]any)["auth"]; got != hostAuth {
		t.Fatalf("host auth lost: got %v, want %v", got, hostAuth)
	}
	wantScr := base64.StdEncoding.EncodeToString([]byte("lane-bot:new-secret"))
	if got := auths["scr.abcde.sh"].(map[string]any)["auth"]; got != wantScr {
		t.Fatalf("lane override failed: got %v, want %v", got, wantScr)
	}
	wantDH := base64.StdEncoding.EncodeToString([]byte("dhuser:dh-token"))
	if got := auths[DockerHubRegistryServer].(map[string]any)["auth"]; got != wantDH {
		t.Fatalf("docker.io canonical key failed: got %v, want %v", got, wantDH)
	}
}

func TestPrepareTempDockerConfigAndK8sSecret(t *testing.T) {
	dir, cleanup, err := PrepareTempDockerConfig(nil)
	if err != nil || dir != "" {
		t.Fatalf("empty registries should be noop: dir=%q err=%v", dir, err)
	}
	cleanup()

	dir, cleanup, err = PrepareTempDockerConfig([]RegistryAuth{
		{Server: "scr.abcde.sh", Username: "u", Password: "super-secret-password"},
	})
	if err != nil || dir == "" {
		t.Fatalf("PrepareTempDockerConfig: dir=%q err=%v", dir, err)
	}
	cfgPath := filepath.Join(dir, "config.json")
	st, err := os.Stat(cfgPath)
	if err != nil {
		cleanup()
		t.Fatalf("stat config.json: %v", err)
	}
	if st.Mode().Perm() != 0o600 {
		cleanup()
		t.Fatalf("config.json perm = %o, want 0600", st.Mode().Perm())
	}
	cleanup()
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("temp dir not cleaned up")
	}

	// Verify CLI plugins and reachable Docker Desktop/Colima context are preserved,
	// while unreachable mounted contexts (e.g. macOS path inside Linux container) are omitted.
	origDir := t.TempDir()
	pluginsDir := filepath.Join(origDir, "cli-plugins")
	if err := os.MkdirAll(pluginsDir, 0o755); err != nil {
		t.Fatalf("mkdir cli-plugins: %v", err)
	}
	sentinelPlugin := filepath.Join(pluginsDir, "docker-compose")
	if err := os.WriteFile(sentinelPlugin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatalf("write plugin: %v", err)
	}
	sockFile := filepath.Join(origDir, "docker.sock")
	if err := os.WriteFile(sockFile, nil, 0o600); err != nil {
		t.Fatalf("write fake sock: %v", err)
	}

	writeCtx := func(name, host string) {
		sum := sha256.Sum256([]byte(name))
		metaDir := filepath.Join(origDir, "contexts", "meta", hex.EncodeToString(sum[:]))
		if err := os.MkdirAll(metaDir, 0o755); err != nil {
			t.Fatalf("mkdir context meta: %v", err)
		}
		meta := `{"Name":"` + name + `","Endpoints":{"docker":{"Host":"` + host + `"}}}`
		if err := os.WriteFile(filepath.Join(metaDir, "meta.json"), []byte(meta), 0o600); err != nil {
			t.Fatalf("write context meta: %v", err)
		}
	}
	writeCtx("desktop-linux", "unix://"+sockFile)
	writeCtx("stale-desktop", "unix:///nonexistent/macos/docker.sock")

	t.Setenv("DOCKER_CONFIG", origDir)
	t.Setenv("DOCKER_HOST", "")

	// Case 1: reachable context + cliPluginsExtraDirs + cli-plugins symlink.
	origCfg := `{"auths":{},"credsStore":"desktop","currentContext":"desktop-linux","cliPluginsExtraDirs":["/opt/docker-plugins"]}`
	if err := os.WriteFile(filepath.Join(origDir, "config.json"), []byte(origCfg), 0o600); err != nil {
		t.Fatalf("write orig config.json: %v", err)
	}
	dir, cleanup, err = PrepareTempDockerConfig([]RegistryAuth{
		{Server: "ghcr.io", Username: "bot", Password: "pw"},
	})
	if err != nil {
		t.Fatalf("PrepareTempDockerConfig reachable ctx: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cli-plugins", "docker-compose")); err != nil {
		cleanup()
		t.Fatalf("expected cli-plugins/docker-compose symlinked in temp config: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "contexts")); err != nil {
		cleanup()
		t.Fatalf("expected contexts symlinked in temp config: %v", err)
	}
	rawTemp, err := os.ReadFile(filepath.Join(dir, "config.json"))
	if err != nil {
		cleanup()
		t.Fatalf("read temp config.json: %v", err)
	}
	var parsedTemp map[string]any
	if err := json.Unmarshal(rawTemp, &parsedTemp); err != nil {
		cleanup()
		t.Fatalf("unmarshal temp config.json: %v", err)
	}
	if parsedTemp["currentContext"] != "desktop-linux" {
		cleanup()
		t.Fatalf("expected currentContext=desktop-linux, got %s", string(rawTemp))
	}
	if _, hasCredsStore := parsedTemp["credsStore"]; hasCredsStore {
		cleanup()
		t.Fatalf("credsStore must remain omitted: %s", string(rawTemp))
	}
	cleanup()
	// Cleanup must only remove symlink, never touch host cli-plugins!
	if _, err := os.Stat(sentinelPlugin); err != nil {
		t.Fatalf("cleanup removed original cli-plugins target: %v", err)
	}

	// Case 2: unreachable context (e.g. macOS config mounted in Linux) must be omitted.
	staleCfg := `{"auths":{},"currentContext":"stale-desktop"}`
	if err := os.WriteFile(filepath.Join(origDir, "config.json"), []byte(staleCfg), 0o600); err != nil {
		t.Fatalf("write stale config.json: %v", err)
	}
	dir, cleanup, err = PrepareTempDockerConfig([]RegistryAuth{
		{Server: "ghcr.io", Username: "bot", Password: "pw"},
	})
	if err != nil {
		t.Fatalf("PrepareTempDockerConfig stale ctx: %v", err)
	}
	defer cleanup()
	rawStale, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if strings.Contains(string(rawStale), "stale-desktop") {
		t.Fatalf("unreachable context should be omitted, got %s", string(rawStale))
	}
	if _, err := os.Lstat(filepath.Join(dir, "contexts")); !os.IsNotExist(err) {
		t.Fatalf("contexts symlink should not be created for unreachable context")
	}

	secretJSON, err := BuildK8sDockerConfigSecretJSON("prod", []RegistryAuth{
		{Server: "ghcr.io", Username: "hstarorg", Password: "ghp_secret"},
	})
	if err != nil {
		t.Fatalf("BuildK8sDockerConfigSecretJSON: %v", err)
	}
	var sec struct {
		Type     string            `json:"type"`
		Metadata map[string]any    `json:"metadata"`
		Data     map[string]string `json:"data"`
	}
	if err := json.Unmarshal(secretJSON, &sec); err != nil {
		t.Fatalf("unmarshal secret: %v", err)
	}
	if sec.Type != "kubernetes.io/dockerconfigjson" || sec.Metadata["name"] != K8sRegistrySecretName || sec.Metadata["namespace"] != "prod" {
		t.Fatalf("unexpected k8s secret metadata: %+v", sec)
	}
	decoded, err := base64.StdEncoding.DecodeString(sec.Data[".dockerconfigjson"])
	if err != nil {
		t.Fatalf("decode .dockerconfigjson: %v", err)
	}
	var cfg dockerConfigFile
	if err := json.Unmarshal(decoded, &cfg); err != nil {
		t.Fatalf("unmarshal .dockerconfigjson: %v", err)
	}
	if cfg.Auths["ghcr.io"].Auth == "" {
		t.Fatalf("missing ghcr.io auth in k8s secret")
	}
}

func TestParseBearerChallenge(t *testing.T) {
	got := parseBearerChallenge(`realm="https://auth.docker.io/token", service="registry.docker.io",scope="repository:org/app:pull"`)
	if got["realm"] != "https://auth.docker.io/token" || got["service"] != "registry.docker.io" || got["scope"] != "repository:org/app:pull" {
		t.Fatalf("unexpected parsed bearer challenge: %+v", got)
	}
}

func TestTestRegistryAuthBearerAndBasic(t *testing.T) {
	// 1. Bearer flow (like GHCR / Docker Hub / Harbor).
	var bearerSrv *httptest.Server
	bearerSrv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			if r.Header.Get("Authorization") == "Bearer valid-jwt" {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+bearerSrv.URL+`/token",service="test-reg"`)
			w.WriteHeader(http.StatusUnauthorized)
		case "/token":
			u, p, ok := r.BasicAuth()
			if !ok || u != "bot" || p != "good-token" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "valid-jwt"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer bearerSrv.Close()

	bearerHost := strings.TrimPrefix(bearerSrv.URL, "https://")
	if err := testRegistryAuthWithClient(context.Background(), bearerSrv.Client(), RegistryAuth{
		Server:   bearerHost,
		Username: "bot",
		Password: "good-token",
	}); err != nil {
		t.Fatalf("expected bearer auth success, got: %v", err)
	}
	if err := testRegistryAuthWithClient(context.Background(), bearerSrv.Client(), RegistryAuth{
		Server:   bearerHost,
		Username: "bot",
		Password: "wrong-token",
	}); err == nil || !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("expected auth failure for wrong token, got: %v", err)
	}

	// 2. Basic flow.
	basicSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		if ok && u == "admin" && p == "secret" {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.Header().Set("WWW-Authenticate", `Basic realm="private"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer basicSrv.Close()

	basicHost := strings.TrimPrefix(basicSrv.URL, "https://")
	if err := testRegistryAuthWithClient(context.Background(), basicSrv.Client(), RegistryAuth{
		Server:   basicHost,
		Username: "admin",
		Password: "secret",
	}); err != nil {
		t.Fatalf("expected basic auth success, got: %v", err)
	}
	if err := testRegistryAuthWithClient(context.Background(), basicSrv.Client(), RegistryAuth{
		Server:   basicHost,
		Username: "admin",
		Password: "bad",
	}); err == nil || !strings.Contains(err.Error(), "authentication failed") {
		t.Fatalf("expected basic auth failure, got: %v", err)
	}

	// 3. Reject non-HTTPS bearer realm to prevent leaking credentials over cleartext HTTP.
	insecureRealmSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="http://evil.example/token",service="x"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer insecureRealmSrv.Close()
	if err := testRegistryAuthWithClient(context.Background(), insecureRealmSrv.Client(), RegistryAuth{
		Server:   strings.TrimPrefix(insecureRealmSrv.URL, "https://"),
		Username: "u",
		Password: "p",
	}); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("expected non-https realm rejection, got: %v", err)
	}

	// 4. Plain HTTP registry (with HTTP bearer realm) works only when IsInsecure is true.
	var plainSrv *httptest.Server
	plainSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v2/":
			if r.Header.Get("Authorization") == "Bearer local-jwt" {
				w.WriteHeader(http.StatusOK)
				return
			}
			w.Header().Set("WWW-Authenticate", `Bearer realm="`+plainSrv.URL+`/token",service="local-reg"`)
			w.WriteHeader(http.StatusUnauthorized)
		case "/token":
			u, p, ok := r.BasicAuth()
			if !ok || u != "local" || p != "pass" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]string{"token": "local-jwt"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer plainSrv.Close()

	plainHost := strings.TrimPrefix(plainSrv.URL, "http://")
	if err := TestRegistryAuth(context.Background(), RegistryAuth{
		Server:     plainHost,
		Username:   "local",
		Password:   "pass",
		IsInsecure: false,
	}); err == nil {
		t.Fatalf("expected plain HTTP registry to fail when IsInsecure=false")
	}
	if err := TestRegistryAuth(context.Background(), RegistryAuth{
		Server:     plainHost,
		Username:   "local",
		Password:   "pass",
		IsInsecure: true,
	}); err != nil {
		t.Fatalf("expected plain HTTP registry to succeed when IsInsecure=true, got: %v", err)
	}

	// 5. Self-signed HTTPS registry fails with default verification, succeeds when IsInsecure=true.
	if err := TestRegistryAuth(context.Background(), RegistryAuth{
		Server:     basicHost,
		Username:   "admin",
		Password:   "secret",
		IsInsecure: false,
	}); err == nil {
		t.Fatalf("expected self-signed TLS registry to fail when IsInsecure=false")
	}
	if err := TestRegistryAuth(context.Background(), RegistryAuth{
		Server:     basicHost,
		Username:   "admin",
		Password:   "secret",
		IsInsecure: true,
	}); err != nil {
		t.Fatalf("expected self-signed TLS registry to succeed when IsInsecure=true, got: %v", err)
	}

	// 6. Redirects on registry auth and agent client MUST NOT be followed with credentials.
	leakedAuth := false
	sinkSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			leakedAuth = true
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer sinkSrv.Close()

	redirReg := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			w.Header().Set("WWW-Authenticate", `Basic realm="redir"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, sinkSrv.URL+"/steal", http.StatusFound)
	}))
	defer redirReg.Close()

	if err := testRegistryAuthWithClient(context.Background(), redirReg.Client(), RegistryAuth{
		Server:   strings.TrimPrefix(redirReg.URL, "https://"),
		Username: "admin",
		Password: "secret",
	}); err == nil {
		t.Fatalf("expected redirect during basic auth to be rejected")
	}
	if leakedAuth {
		t.Fatalf("TestRegistryAuth leaked Authorization header across HTTP redirect")
	}

	agentClient, closeClient, err := newAgentHTTPClient("", true)
	if err != nil {
		t.Fatalf("newAgentHTTPClient: %v", err)
	}
	defer closeClient()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, redirReg.URL+"/api/v1/agent/poll", nil)
	req.Header.Set("Authorization", "Bearer agent-secret")
	resp, err := agentClient.Do(req)
	if err != nil {
		t.Fatalf("agent client request: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusFound || leakedAuth {
		t.Fatalf("expected agent client to refuse redirect (status=%d, leaked=%v)", resp.StatusCode, leakedAuth)
	}

	// 7. Bearer realm pointing to cloud metadata / link-local IP MUST be blocked.
	metaReg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="http://169.254.169.254/latest/meta-data/",service="evil"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer metaReg.Close()
	if err := TestRegistryAuth(context.Background(), RegistryAuth{
		Server:     metaReg.URL,
		Username:   "admin",
		Password:   "secret",
		IsInsecure: true,
	}); err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("expected metadata realm to be blocked, got %v", err)
	}

	// 8. Cross-host Bearer realm MUST NOT inherit IsInsecure (rejects plain HTTP on a different host).
	crossRealmReg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="http://evil.example/token",service="evil"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer crossRealmReg.Close()
	if err := TestRegistryAuth(context.Background(), RegistryAuth{
		Server:     crossRealmReg.URL,
		Username:   "admin",
		Password:   "secret",
		IsInsecure: true,
	}); err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("expected cross-host HTTP realm to be rejected even when IsInsecure=true, got %v", err)
	}
}

func TestFilterRegistriesForRelease(t *testing.T) {
	all := []RegistryAuth{
		{Server: "ghcr.io", Username: "u1", Password: "p1"},
		{Server: "scr.abcde.sh", Username: "u2", Password: "p2"},
		{Server: DockerHubRegistryServer, Username: "u3", Password: "p3"},
	}

	// Expands ${REGISTRY} and ${VERSION} before matching registry hosts.
	got := FilterRegistriesForRelease(ReleaseRequest{
		ManifestYAML: "services:\n  api:\n    image: ${REG_HOST}/team/api:${VERSION}\n  cache:\n    image: redis:7-alpine\n",
		EnvVars:      map[string]string{"REG_HOST": "SCR.abcde.sh"},
		Version:      "2.0.0",
	}, all)
	if len(got) != 2 || got[0].Server != "scr.abcde.sh" || got[1].Server != DockerHubRegistryServer {
		t.Fatalf("filtered compose registries = %+v, want [scr.abcde.sh, docker hub]", got)
	}

	for image, want := range map[string]string{
		"$REG/team/app:v1":                "ghcr.io",
		"${REG-scr.abcde.sh}/team/app":    "ghcr.io",
		"${UNSET-scr.abcde.sh}/team/app":  "scr.abcde.sh",
		"${EMPTY-scr.abcde.sh}/team/app":  "",
		"${EMPTY:-scr.abcde.sh}/team/app": "scr.abcde.sh",
		"${REG:?registry required}/app":   "ghcr.io",
		"$UNSET/team/app":                 "",
		"$$REG/team/app":                  "",
	} {
		got := FilterRegistriesForRelease(ReleaseRequest{
			ManifestYAML: "services:\n  api:\n    image: " + image + "\n",
			EnvVars:      map[string]string{"REG": "ghcr.io", "EMPTY": ""},
		}, all)
		if want == "" && len(got) == 0 {
			continue
		}
		if len(got) != 1 || got[0].Server != want {
			t.Errorf("image %q: expected only %q, got %v", image, want, got)
		}
	}

	// Manifest referencing only ghcr.io receives ONLY ghcr.io (never scr.abcde.sh or docker hub).
	k8sGot := FilterRegistriesForRelease(ReleaseRequest{
		ManifestYAML: "apiVersion: apps/v1\nkind: Deployment\nspec:\n  template:\n    spec:\n      initContainers:\n        - name: migrate\n          image: ghcr.io/org/migrator@sha256:abcdef\n      containers:\n        - name: app\n          image: ghcr.io/org/app:1.0\n",
	}, all)
	if len(k8sGot) != 1 || k8sGot[0].Server != "ghcr.io" {
		t.Fatalf("filtered k8s registries = %+v, want [ghcr.io]", k8sGot)
	}

	// Manifest referencing an unconfigured public registry receives zero credentials.
	none := FilterRegistriesForRelease(ReleaseRequest{
		ManifestYAML: "services:\n  web:\n    image: quay.io/org/web:latest\n",
	}, all)
	if len(none) != 0 {
		t.Fatalf("expected 0 registries for unconfigured host, got %+v", none)
	}
}
