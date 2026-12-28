package auth

import (
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
)

const sessionTouchInterval = 60 * time.Second

type SessionMeta struct {
	Device     string
	DeviceType string
	OS         string
	Browser    string
	IP         string
	Location   string
	LastSeenAt time.Time
}

func extractSessionMeta(c *echo.Context, now time.Time) SessionMeta {
	ua := c.Request().UserAgent()
	device, deviceType, osName, browser := parseUserAgent(ua)
	ip := extractClientIP(c)
	return SessionMeta{
		Device:     device,
		DeviceType: deviceType,
		OS:         osName,
		Browser:    browser,
		IP:         ip,
		Location:   extractLocation(c.Request().Header, ip),
		LastSeenAt: now.UTC(),
	}
}

// extractClientIP trusts proxy IP headers only when the direct peer is a local/private reverse proxy.
func extractClientIP(c *echo.Context) string {
	direct := strings.TrimSpace(c.RealIP())
	addr, err := netip.ParseAddr(direct)
	if err != nil {
		return direct
	}
	addr = addr.Unmap()
	if !(addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast()) {
		return addr.String()
	}

	h := c.Request().Header
	for _, key := range []string{"CF-Connecting-IP", "X-Real-IP"} {
		if candidate := parseSingleIP(h.Get(key)); candidate != "" {
			return candidate
		}
	}
	if xff := h.Get("X-Forwarded-For"); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if candidate := parseSingleIP(first); candidate != "" {
			return candidate
		}
	}
	return addr.String()
}

func parseSingleIP(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.Unmap().String()
	}
	return ""
}

func (m SessionMeta) toDataMap() map[string]any {
	data := map[string]any{
		"last_seen_at": m.LastSeenAt.UTC().Format(time.RFC3339),
	}
	if m.Device != "" {
		data["device"] = m.Device
	}
	if m.DeviceType != "" {
		data["device_type"] = m.DeviceType
	}
	if m.OS != "" {
		data["os"] = m.OS
	}
	if m.Browser != "" {
		data["browser"] = m.Browser
	}
	if m.IP != "" {
		data["ip"] = m.IP
	}
	if m.Location != "" {
		data["location"] = m.Location
	}
	return data
}

func sessionMetaFromData(data map[string]any, fallbackCreatedAt time.Time) SessionMeta {
	meta := SessionMeta{
		LastSeenAt: fallbackCreatedAt,
	}
	if data == nil {
		return meta
	}
	meta.Device = stringField(data, "device")
	meta.DeviceType = stringField(data, "device_type")
	meta.OS = stringField(data, "os")
	meta.Browser = stringField(data, "browser")
	meta.IP = stringField(data, "ip")
	meta.Location = stringField(data, "location")
	if raw := stringField(data, "last_seen_at"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			meta.LastSeenAt = parsed
		}
	}
	return meta
}

func shouldTouchSession(data map[string]any, incoming SessionMeta) bool {
	if data == nil {
		return true
	}
	raw := stringField(data, "last_seen_at")
	if raw == "" {
		return true
	}
	lastSeen, err := time.Parse(time.RFC3339, raw)
	if err != nil || incoming.LastSeenAt.Sub(lastSeen) >= sessionTouchInterval {
		return true
	}
	if incoming.IP != "" && incoming.IP != stringField(data, "ip") {
		return true
	}
	if incoming.Browser != "" && stringField(data, "browser") == "" {
		return true
	}
	if incoming.OS != "" && stringField(data, "os") == "" {
		return true
	}
	if incoming.Location != "" && incoming.Location != stringField(data, "location") {
		return true
	}
	return false
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func parseUserAgent(ua string) (device, deviceType, osName, browser string) {
	s := strings.TrimSpace(ua)
	if s == "" {
		return "", "unknown", "", ""
	}
	lower := strings.ToLower(s)

	switch {
	case strings.Contains(lower, "iphone"):
		device, deviceType, osName = "iPhone", "mobile", "iOS"
	case strings.Contains(lower, "ipad"):
		device, deviceType, osName = "iPad", "tablet", "iPadOS"
	case strings.Contains(lower, "android"):
		osName = "Android"
		if strings.Contains(lower, "mobile") {
			device, deviceType = "Android", "mobile"
		} else {
			device, deviceType = "Android Tablet", "tablet"
		}
	case strings.Contains(lower, "macintosh") || strings.Contains(lower, "mac os x"):
		device, deviceType, osName = "Macintosh", "desktop", "macOS"
	case strings.Contains(lower, "windows"):
		device, deviceType, osName = "PC", "desktop", "Windows"
	case strings.Contains(lower, "cros"):
		device, deviceType, osName = "Chromebook", "desktop", "ChromeOS"
	case strings.Contains(lower, "linux") || strings.Contains(lower, "x11"):
		device, deviceType, osName = "Linux", "desktop", "Linux"
	default:
		deviceType = "unknown"
	}

	switch {
	case strings.Contains(lower, "edg/") || strings.Contains(lower, "edga/") || strings.Contains(lower, "edgios/"):
		browser = "Edge"
	case strings.Contains(lower, "opr/") || strings.Contains(lower, "opera"):
		browser = "Opera"
	case strings.Contains(lower, "firefox/") || strings.Contains(lower, "fxios/"):
		browser = "Firefox"
	case strings.Contains(lower, "chrome/") || strings.Contains(lower, "crios/"):
		browser = "Chrome"
	case strings.Contains(lower, "safari/"):
		browser = "Safari"
	case strings.HasPrefix(lower, "curl/"):
		browser = "curl"
	}
	return device, deviceType, osName, browser
}

func extractLocation(h http.Header, ip string) string {
	for _, key := range []string{
		"CF-IPCountry",
		"X-Vercel-IP-Country",
		"CloudFront-Viewer-Country",
		"X-Geo-Country",
	} {
		val := strings.TrimSpace(h.Get(key))
		if val == "" || len(val) > 32 {
			continue
		}
		upper := strings.ToUpper(val)
		if upper == "XX" || upper == "T1" || upper == "UNKNOWN" {
			continue
		}
		return val
	}
	if addr, err := netip.ParseAddr(ip); err == nil {
		addr = addr.Unmap()
		if addr.IsLoopback() || addr.IsPrivate() || addr.IsLinkLocalUnicast() {
			return "Local network"
		}
	}
	return ""
}
