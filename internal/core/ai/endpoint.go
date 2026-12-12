package ai

import (
	"errors"
	"net"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"unicode"
)

var ErrEndpoint = errors.New("invalid AI service address")

// NormalizeEndpoint accepts a service host, base URL, or compatible API URL.
func NormalizeEndpoint(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ErrUnconfigured
	}
	if strings.ContainsAny(raw, "?#\\") || strings.ContainsFunc(raw, unicode.IsSpace) {
		return "", ErrEndpoint
	}
	bare := !strings.Contains(raw, "://")
	if bare {
		// A bare IPv6 literal needs brackets when used as a URL authority.
		host, path, slash := strings.Cut(raw, "/")
		if ip, err := netip.ParseAddr(host); err == nil && ip.Is6() {
			raw = "[" + host + "]"
			if slash {
				raw += "/" + path
			}
		}
		raw = "https://" + raw
	}

	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || strings.HasSuffix(u.Host, ":") ||
		(u.Scheme != "http" && u.Scheme != "https") {
		return "", ErrEndpoint
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if strings.HasPrefix(u.Host, "[") {
		if ip, err := netip.ParseAddr(u.Hostname()); err != nil || !ip.Is6() {
			return "", ErrEndpoint
		}
		host = "[" + u.Hostname() + "]"
	} else if strings.Contains(host, ":") {
		return "", ErrEndpoint
	}
	if port != "" {
		value, err := strconv.ParseUint(port, 10, 16)
		if err != nil || value == 0 {
			return "", ErrEndpoint
		}
	}
	if bare && localHost(u.Hostname()) {
		u.Scheme = "http"
		if port == "" {
			port = "11434"
		}
	}
	u.Host = host
	if port != "" {
		u.Host = net.JoinHostPort(strings.Trim(host, "[]"), port)
	}

	path := strings.TrimRight(u.EscapedPath(), "/")
	for _, suffix := range []string{"/v1/chat/completions", "/v1/models"} {
		if strings.HasSuffix(path, suffix) {
			path = strings.TrimSuffix(path, suffix) + "/v1"
			break
		}
	}
	if !strings.HasSuffix(path, "/v1") {
		path += "/v1"
	}
	u.Path, _ = url.PathUnescape(path)
	u.RawPath = path
	return u.String(), nil
}

// IsLocal reports whether an HTTP(S) endpoint explicitly names a loopback host.
func IsLocal(endpoint string) bool {
	u, err := url.Parse(endpoint)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && localHost(u.Hostname())
}

func localHost(host string) bool {
	ip, err := netip.ParseAddr(host)
	return strings.EqualFold(host, "localhost") || (err == nil && ip.Unmap().IsLoopback())
}
