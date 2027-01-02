package provider

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	DockerHubRegistryServer = "https://index.docker.io/v1/"
	K8sRegistrySecretName   = "lane-registry-auth"
)

// K8sProjectRegistrySecretName returns the project-scoped imagePullSecret name so
// multiple projects in the same namespace never overwrite each other's filtered credentials
// and secrets are cleaned up automatically on prune/down.
func K8sProjectRegistrySecretName(projectName string) string {
	if strings.TrimSpace(projectName) == "" {
		return K8sRegistrySecretName
	}
	return projectName + "-registry-auth"
}

// RegistryServerFromImage resolves a container image reference to its canonical registry server
// following Docker/OCI reference rules (defaults to DockerHubRegistryServer when no host is specified).
func RegistryServerFromImage(image string) (string, error) {
	ref := strings.TrimSpace(image)
	if ref == "" {
		return "", errors.New("empty image reference")
	}
	// Strip optional @digest before inspecting the first path component.
	if at := strings.IndexByte(ref, '@'); at >= 0 {
		ref = ref[:at]
	}
	first, _, hasSlash := strings.Cut(ref, "/")
	if first == "" || strings.Contains(first, "$") {
		return "", errors.New("unresolved registry in image reference")
	}
	if !hasSlash || (!strings.ContainsAny(first, ".:") && !strings.EqualFold(first, "localhost")) {
		return DockerHubRegistryServer, nil
	}
	return NormalizeRegistryServer(first)
}

// FilterRegistriesForRelease returns only the global registry credentials whose canonical server
// is actually referenced by an image in the template-expanded manifest_yaml.
func FilterRegistriesForRelease(req ReleaseRequest, all []RegistryAuth) []RegistryAuth {
	if len(all) == 0 || strings.TrimSpace(req.ManifestYAML) == "" {
		return nil
	}
	vars := mergedVars(req)
	rendered := RenderTemplateVars(req.ManifestYAML, vars)
	referenced := extractReferencedRegistryServers(rendered, vars)
	if len(referenced) == 0 {
		return nil
	}
	filtered := make([]RegistryAuth, 0, len(referenced))
	for _, r := range all {
		srv, err := NormalizeRegistryServer(r.Server)
		if err != nil {
			continue
		}
		if _, ok := referenced[srv]; ok {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func extractReferencedRegistryServers(manifestYAML string, vars map[string]string) map[string]struct{} {
	servers := make(map[string]struct{})
	dec := yaml.NewDecoder(strings.NewReader(manifestYAML))
	for {
		var doc map[string]any
		err := dec.Decode(&doc)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil
		}
		if services := getMap(doc, "services"); services != nil {
			for name := range services {
				image := stringField(getMap(services, name), "image")
				if srv, err := RegistryServerFromImage(expandComposeImage(image, vars)); err == nil {
					servers[srv] = struct{}{}
				}
			}
		} else {
			collectImageRegistriesFromYAML(doc, servers)
		}
	}
	return servers
}

// Compose interpolates image values from .env after Lane renders the manifest.
func expandComposeImage(image string, vars map[string]string) string {
	return os.Expand(image, func(expr string) string {
		if expr == "$" {
			return "$"
		}
		i := strings.IndexAny(expr, ":-+?")
		if i < 0 {
			return vars[expr]
		}
		value, set := vars[expr[:i]]
		op, nonempty := strings.CutPrefix(expr[i:], ":")
		if nonempty && value == "" {
			set = false
		}
		switch {
		case strings.HasPrefix(op, "-") && !set:
			return op[1:]
		case strings.HasPrefix(op, "+") && set:
			return op[1:]
		case strings.HasPrefix(op, "?") && !set:
			return "$"
		}
		return value
	})
}

func collectImageRegistriesFromYAML(node any, dst map[string]struct{}) {
	switch v := node.(type) {
	case map[string]any:
		for k, val := range v {
			if k == "image" {
				if img, ok := val.(string); ok {
					if srv, err := RegistryServerFromImage(img); err == nil {
						dst[srv] = struct{}{}
					}
				}
				continue
			}
			collectImageRegistriesFromYAML(val, dst)
		}
	case []any:
		for _, item := range v {
			collectImageRegistriesFromYAML(item, dst)
		}
	}
}

type RegistryAuth struct {
	Server     string `json:"server"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	IsInsecure bool   `json:"is_insecure,omitempty"`
}

// NormalizeRegistryServer canonicalizes a registry host or URL for Docker config.json.
func NormalizeRegistryServer(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("registry server is required")
	}
	if strings.ContainsAny(s, " \t\r\n?#") {
		return "", errors.New("registry server must not contain spaces or query fragments")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", errors.New("invalid registry server")
	}
	host := strings.ToLower(u.Host)
	path := strings.TrimRight(strings.ToLower(u.Path), "/")

	switch host {
	case "docker.io", "index.docker.io", "registry-1.docker.io", "registry.hub.docker.com":
		if path == "" || path == "/v1" || path == "/v2" {
			return DockerHubRegistryServer, nil
		}
	}
	if path != "" {
		return "", errors.New("registry server should be a hostname (e.g. ghcr.io or scr.abcde.sh)")
	}
	return host, nil
}

type dockerAuthEntry struct {
	Auth     string `json:"auth,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type dockerConfigFile struct {
	Auths               map[string]dockerAuthEntry `json:"auths"`
	CurrentContext      string                     `json:"currentContext,omitempty"`
	CLIPluginsExtraDirs []string                   `json:"cliPluginsExtraDirs,omitempty"`
}

func mergeDockerAuths(existingRaw []byte, registries []RegistryAuth) map[string]dockerAuthEntry {
	auths := make(map[string]dockerAuthEntry, len(registries))

	if len(existingRaw) > 0 {
		var existing dockerConfigFile
		if json.Unmarshal(existingRaw, &existing) == nil {
			for srv, entry := range existing.Auths {
				if entry.Auth != "" {
					auths[srv] = dockerAuthEntry{Auth: entry.Auth}
				} else if entry.Username != "" && entry.Password != "" {
					auths[srv] = dockerAuthEntry{
						Auth: base64.StdEncoding.EncodeToString([]byte(entry.Username + ":" + entry.Password)),
					}
				}
			}
		}
	}

	for _, r := range registries {
		srv, err := NormalizeRegistryServer(r.Server)
		if err != nil {
			continue
		}
		if r.Username == "" && r.Password == "" {
			continue
		}
		auths[srv] = dockerAuthEntry{
			Auth: base64.StdEncoding.EncodeToString([]byte(r.Username + ":" + r.Password)),
		}
	}
	return auths
}

// BuildDockerConfigJSON merges non-empty auths from an existing Docker config.json
// with Lane's configured registries (Lane wins on matching servers).
// Host credsStore and currentContext are intentionally omitted so mounted Desktop configs do not break Linux pulls.
func BuildDockerConfigJSON(existingRaw []byte, registries []RegistryAuth) ([]byte, error) {
	return json.Marshal(dockerConfigFile{Auths: mergeDockerAuths(existingRaw, registries)})
}

// PrepareTempDockerConfig writes a temporary DOCKER_CONFIG directory (0700/0600)
// merging any existing config.json auths with Lane's registries while preserving
// CLI plugins (e.g. ~/.docker/cli-plugins/docker-compose) and reachable Docker contexts.
// When no Lane registries are configured, it returns ("", noop, nil) so Docker's default config is untouched.
func PrepareTempDockerConfig(registries []RegistryAuth) (string, func(), error) {
	noop := func() {}
	if len(registries) == 0 {
		return "", noop, nil
	}

	origDir := defaultDockerConfigDir()
	var existingRaw []byte
	if origDir != "" {
		if raw, err := os.ReadFile(filepath.Join(origDir, "config.json")); err == nil {
			existingRaw = raw
		}
	}

	var existing dockerConfigFile
	if len(existingRaw) > 0 {
		_ = json.Unmarshal(existingRaw, &existing)
	}

	outCfg := dockerConfigFile{
		Auths:               mergeDockerAuths(existingRaw, registries),
		CLIPluginsExtraDirs: existing.CLIPluginsExtraDirs,
	}

	linkContexts := false
	if strings.TrimSpace(os.Getenv("DOCKER_HOST")) == "" &&
		existing.CurrentContext != "" &&
		existing.CurrentContext != "default" &&
		hasReachableDockerContext(origDir, existing.CurrentContext) {
		outCfg.CurrentContext = existing.CurrentContext
		linkContexts = true
	}

	payload, err := json.Marshal(outCfg)
	if err != nil {
		return "", noop, fmt.Errorf("build docker config.json: %w", err)
	}

	dir, err := os.MkdirTemp("", "lane-docker-cfg-*")
	if err != nil {
		return "", noop, fmt.Errorf("create temp docker config dir: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	if err := os.Chmod(dir, 0o700); err != nil {
		cleanup()
		return "", noop, fmt.Errorf("chmod temp docker config dir: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), payload, 0o600); err != nil {
		cleanup()
		return "", noop, fmt.Errorf("write temp docker config.json: %w", err)
	}

	// Preserve user-installed CLI plugins (such as Docker Desktop's docker-compose) when overriding DOCKER_CONFIG.
	if origDir != "" {
		pluginsDir := filepath.Join(origDir, "cli-plugins")
		if info, err := os.Stat(pluginsDir); err == nil && info.IsDir() {
			_ = os.Symlink(pluginsDir, filepath.Join(dir, "cli-plugins"))
		}
		if linkContexts {
			contextsDir := filepath.Join(origDir, "contexts")
			if info, err := os.Stat(contextsDir); err == nil && info.IsDir() {
				_ = os.Symlink(contextsDir, filepath.Join(dir, "contexts"))
			}
		}
	}
	return dir, cleanup, nil
}

func defaultDockerConfigDir() string {
	if cfgDir := strings.TrimSpace(os.Getenv("DOCKER_CONFIG")); cfgDir != "" {
		return cfgDir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".docker")
	}
	return "/root/.docker"
}

// hasReachableDockerContext verifies that the active Docker CLI context metadata exists
// and, for local unix sockets, points to a socket present on this host (skipping stale mounted host configs in containers).
func hasReachableDockerContext(dockerCfgDir, contextName string) bool {
	if dockerCfgDir == "" || contextName == "" {
		return false
	}
	sum := sha256.Sum256([]byte(contextName))
	metaPath := filepath.Join(dockerCfgDir, "contexts", "meta", hex.EncodeToString(sum[:]), "meta.json")
	raw, err := os.ReadFile(metaPath)
	if err != nil {
		return false
	}
	var meta struct {
		Endpoints struct {
			Docker struct {
				Host string `json:"Host"`
			} `json:"docker"`
		} `json:"Endpoints"`
	}
	if err := json.Unmarshal(raw, &meta); err != nil {
		return false
	}
	host := strings.TrimSpace(meta.Endpoints.Docker.Host)
	if host == "" {
		return false
	}
	if sockPath, isUnix := strings.CutPrefix(host, "unix://"); isUnix {
		_, err := os.Stat(sockPath)
		return err == nil
	}
	return true
}

// BuildK8sDockerConfigSecretJSON renders a kubernetes.io/dockerconfigjson Secret manifest for Server-Side Apply.
func BuildK8sDockerConfigSecretJSON(namespace string, registries []RegistryAuth) ([]byte, error) {
	cfgJSON, err := BuildDockerConfigJSON(nil, registries)
	if err != nil {
		return nil, err
	}
	manifest := map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"type":       "kubernetes.io/dockerconfigjson",
		"metadata": map[string]any{
			"name":      K8sRegistrySecretName,
			"namespace": namespace,
			"labels": map[string]string{
				"lane.io/managed-by": "lane",
			},
		},
		"data": map[string]string{
			".dockerconfigjson": base64.StdEncoding.EncodeToString(cfgJSON),
		},
	}
	return json.Marshal(manifest)
}

// MergeRedactSecrets combines project secrets with registry passwords and base64 auth tokens for log redaction.
func MergeRedactSecrets(secrets map[string]string, registries []RegistryAuth) map[string]string {
	if len(registries) == 0 {
		return secrets
	}
	merged := make(map[string]string, len(secrets)+len(registries)*2)
	for k, v := range secrets {
		merged[k] = v
	}
	for i, r := range registries {
		if r.Password != "" {
			merged[fmt.Sprintf("__reg_pw_%d", i)] = r.Password
		}
		if r.Username != "" && r.Password != "" {
			merged[fmt.Sprintf("__reg_auth_%d", i)] = base64.StdEncoding.EncodeToString([]byte(r.Username + ":" + r.Password))
		}
	}
	return merged
}

// TestRegistryAuth verifies connectivity and credentials against a Docker/OCI v2 registry.
// By default it requires verified HTTPS; when auth.IsInsecure is true it allows self-signed TLS and plain HTTP fallback
// only against the registry host itself (cross-host Bearer realms still require verified HTTPS and cannot target cloud metadata IPs).
func TestRegistryAuth(ctx context.Context, auth RegistryAuth) error {
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
		Control:   blockMetadataDialControl,
	}
	baseTr := http.DefaultTransport.(*http.Transport).Clone()
	baseTr.DialContext = dialer.DialContext
	defer baseTr.CloseIdleConnections()

	strictClient := &http.Client{
		Timeout:   10 * time.Second,
		Transport: baseTr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	regClient := strictClient
	if auth.IsInsecure {
		insecureTr := baseTr.Clone()
		insecureTr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit opt-in per registry
		defer insecureTr.CloseIdleConnections()
		regClient = &http.Client{
			Timeout:   10 * time.Second,
			Transport: insecureTr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return testRegistryAuthWithClients(ctx, regClient, strictClient, auth)
}

var awsIPv6MetadataIP = net.ParseIP("fd00:ec2::254")

func isBlockedMetadataIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	return awsIPv6MetadataIP != nil && ip.Equal(awsIPv6MetadataIP)
}

func blockMetadataDialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return errors.New("invalid dial address")
	}
	if isBlockedMetadataIP(net.ParseIP(host)) {
		return errors.New("blocked link-local or cloud metadata address")
	}
	return nil
}

func testRegistryAuthWithClient(ctx context.Context, client *http.Client, auth RegistryAuth) error {
	return testRegistryAuthWithClients(ctx, client, client, auth)
}

func testRegistryAuthWithClients(ctx context.Context, client, strictClient *http.Client, auth RegistryAuth) error {
	if client.CheckRedirect == nil {
		cloned := *client
		cloned.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		client = &cloned
	}
	if strictClient == nil {
		strictClient = client
	} else if strictClient.CheckRedirect == nil {
		cloned := *strictClient
		cloned.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
		strictClient = &cloned
	}
	server, err := NormalizeRegistryServer(auth.Server)
	if err != nil {
		return err
	}
	v2Host := server
	if server == DockerHubRegistryServer {
		v2Host = "registry-1.docker.io"
	}

	candidates := []string{"https://" + v2Host + "/v2/"}
	if auth.IsInsecure {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(auth.Server)), "http://") {
			candidates = []string{"http://" + v2Host + "/v2/", "https://" + v2Host + "/v2/"}
		} else {
			candidates = append(candidates, "http://"+v2Host+"/v2/")
		}
	}

	var (
		v2URL string
		resp  *http.Response
	)
	for _, candidate := range candidates {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, candidate, nil)
		if reqErr != nil {
			return fmt.Errorf("build request: %w", reqErr)
		}
		req.Header.Set("User-Agent", "lane")
		resp, err = client.Do(req)
		if err == nil {
			v2URL = candidate
			break
		}
	}
	if err != nil {
		return fmt.Errorf("cannot reach %s: %w", v2Host, err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusOK {
		return nil
	}
	if resp.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("registry returned HTTP %d", resp.StatusCode)
	}

	challenge := strings.TrimSpace(resp.Header.Get("WWW-Authenticate"))
	lower := strings.ToLower(challenge)

	switch {
	case strings.HasPrefix(lower, "basic"):
		authReq, err := http.NewRequestWithContext(ctx, http.MethodGet, v2URL, nil)
		if err != nil {
			return fmt.Errorf("build auth request: %w", err)
		}
		authReq.Header.Set("User-Agent", "lane")
		authReq.SetBasicAuth(auth.Username, auth.Password)

		authResp, err := client.Do(authReq)
		if err != nil {
			return fmt.Errorf("cannot reach %s: %w", v2Host, err)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(authResp.Body, 4096))
		_ = authResp.Body.Close()

		if authResp.StatusCode == http.StatusOK {
			return nil
		}
		if authResp.StatusCode == http.StatusUnauthorized || authResp.StatusCode == http.StatusForbidden {
			return errors.New("authentication failed: invalid username or password/token")
		}
		return fmt.Errorf("registry returned HTTP %d", authResp.StatusCode)

	case strings.HasPrefix(lower, "bearer "):
		params := parseBearerChallenge(challenge[len("bearer "):])
		realm := params["realm"]
		if realm == "" {
			return errors.New("registry auth challenge missing realm")
		}
		realmURL, err := url.Parse(realm)
		if err != nil || realmURL == nil || realmURL.Host == "" {
			return errors.New("registry auth realm must be a valid https URL")
		}
		if ip := net.ParseIP(realmURL.Hostname()); ip != nil && isBlockedMetadataIP(ip) {
			return errors.New("registry auth realm targets a blocked link-local or metadata address")
		}
		v2Hostname := v2Host
		if h, _, splitErr := net.SplitHostPort(v2Host); splitErr == nil {
			v2Hostname = h
		}
		sameRealmHost := strings.EqualFold(realmURL.Hostname(), v2Hostname)
		allowInsecureRealm := auth.IsInsecure && sameRealmHost
		validScheme := realmURL.Scheme == "https" || (allowInsecureRealm && realmURL.Scheme == "http")
		if !validScheme {
			if allowInsecureRealm {
				return errors.New("registry auth realm must be a valid http or https URL")
			}
			return errors.New("registry auth realm must be a valid https URL")
		}
		q := realmURL.Query()
		if svc := params["service"]; svc != "" {
			q.Set("service", svc)
		}
		if scope := params["scope"]; scope != "" {
			q.Set("scope", scope)
		}
		realmURL.RawQuery = q.Encode()

		tokenReq, err := http.NewRequestWithContext(ctx, http.MethodGet, realmURL.String(), nil)
		if err != nil {
			return fmt.Errorf("build token request: %w", err)
		}
		tokenReq.Header.Set("User-Agent", "lane")
		tokenReq.SetBasicAuth(auth.Username, auth.Password)

		realmClient := strictClient
		if allowInsecureRealm {
			realmClient = client
		}
		tokenResp, err := realmClient.Do(tokenReq)
		if err != nil {
			return fmt.Errorf("token service unreachable: %w", err)
		}
		rawTokenBody, err := io.ReadAll(io.LimitReader(tokenResp.Body, 64<<10))
		_ = tokenResp.Body.Close()
		if err != nil {
			return fmt.Errorf("read token response: %w", err)
		}

		if tokenResp.StatusCode == http.StatusUnauthorized || tokenResp.StatusCode == http.StatusForbidden {
			return errors.New("authentication failed: invalid username or password/token")
		}
		if tokenResp.StatusCode != http.StatusOK {
			return fmt.Errorf("token service returned HTTP %d", tokenResp.StatusCode)
		}

		var tok struct {
			Token       string `json:"token"`
			AccessToken string `json:"access_token"`
		}
		if err := json.Unmarshal(rawTokenBody, &tok); err != nil {
			return errors.New("invalid token response from registry")
		}
		bearer := tok.Token
		if bearer == "" {
			bearer = tok.AccessToken
		}
		if bearer == "" || strings.ContainsAny(bearer, "\r\n") {
			return errors.New("registry returned invalid auth token")
		}

		verifyReq, err := http.NewRequestWithContext(ctx, http.MethodGet, v2URL, nil)
		if err != nil {
			return fmt.Errorf("build verify request: %w", err)
		}
		verifyReq.Header.Set("User-Agent", "lane")
		verifyReq.Header.Set("Authorization", "Bearer "+bearer)

		verifyResp, err := client.Do(verifyReq)
		if err != nil {
			return fmt.Errorf("cannot reach %s: %w", v2Host, err)
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(verifyResp.Body, 4096))
		_ = verifyResp.Body.Close()

		if verifyResp.StatusCode == http.StatusOK {
			return nil
		}
		if verifyResp.StatusCode == http.StatusUnauthorized || verifyResp.StatusCode == http.StatusForbidden {
			return errors.New("authentication failed: registry rejected token")
		}
		return fmt.Errorf("registry returned HTTP %d", verifyResp.StatusCode)

	default:
		return errors.New("unsupported registry authentication scheme")
	}
}

func parseBearerChallenge(rest string) map[string]string {
	out := make(map[string]string)
	s := rest
	for len(s) > 0 {
		s = strings.TrimLeft(s, " ,\t")
		if s == "" {
			break
		}
		eq := strings.IndexByte(s, '=')
		if eq <= 0 {
			break
		}
		key := strings.ToLower(strings.TrimSpace(s[:eq]))
		s = s[eq+1:]
		if len(s) == 0 {
			break
		}
		if s[0] == '"' {
			s = s[1:]
			end := strings.IndexByte(s, '"')
			if end < 0 {
				out[key] = s
				break
			}
			out[key] = s[:end]
			s = s[end+1:]
		} else {
			end := strings.IndexByte(s, ',')
			if end < 0 {
				out[key] = strings.TrimSpace(s)
				break
			}
			out[key] = strings.TrimSpace(s[:end])
			s = s[end+1:]
		}
	}
	return out
}
