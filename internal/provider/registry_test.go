package provider

import (
	"context"
	"encoding/base64"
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
}
