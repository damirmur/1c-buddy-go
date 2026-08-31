package onec

import (
	"crypto/tls"
	"net"
	"net/url"
	"strings"
	"time"
)

func insecureTLS() *tls.Config {
	return &tls.Config{InsecureSkipVerify: true}
}

func oldestSession(sessions map[string]*ConversationSession) string {
	var oldest string
	var oldestTime time.Time
	first := true
	for id, s := range sessions {
		if first || s.LastUsed.Before(oldestTime) {
			oldest = id
			oldestTime = s.LastUsed
			first = false
		}
	}
	return oldest
}

func mostRecentSession(sessions map[string]*ConversationSession) string {
	var recent string
	var recentTime time.Time
	first := true
	for id, s := range sessions {
		if first || s.LastUsed.After(recentTime) {
			recent = id
			recentTime = s.LastUsed
			first = false
		}
	}
	return recent
}

func (c *Client) cleanupOldSessions() {
	now := time.Now()
	ttl := time.Duration(c.settings.SessionTTL) * time.Second
	for id, s := range c.sessions {
		if now.Sub(s.LastUsed) > ttl {
			delete(c.sessions, id)
		}
	}
}

// isPrivateMCPURL mirrors is_private_mcp_url: only localhost/private allowed.
func isPrivateMCPURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "localhost" || host == "127.0.0.1" || host == "::1" {
		return true
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		// try parse directly
		if ip := net.ParseIP(host); ip != nil {
			return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
		}
		return false
	}
	if len(ips) == 0 {
		return false
	}
	for _, ip := range ips {
		if !(ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()) {
			return false
		}
	}
	return true
}
