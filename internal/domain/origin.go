package domain

import (
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// CanonicalOrigin validates a web origin such as https://hub.example.com:8486
// and returns it with a lower-case scheme and host and without a default port.
// Paths, queries, fragments and user information are rejected.
func CanonicalOrigin(raw string) (string, error) {
	invalid := errors.New("origin must look like https://host or https://host:port")
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Opaque != "" || parsed.User != nil || parsed.Path != "" ||
		parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(raw, "#") {
		return "", invalid
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", invalid
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" || strings.HasSuffix(parsed.Host, ":") {
		return "", invalid
	}
	// Browsers send ASCII (punycode) host names; anything else would never match.
	if net.ParseIP(host) == nil && strings.Trim(host, "abcdefghijklmnopqrstuvwxyz0123456789.-_") != "" {
		return "", errors.New("origin host must be ASCII; write an internationalised domain in its xn-- form")
	}
	port := parsed.Port()
	if port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return "", invalid
		}
		port = strconv.Itoa(number)
		if (scheme == "http" && number == 80) || (scheme == "https" && number == 443) {
			port = ""
		}
	}
	switch {
	case port != "":
		host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"):
		host = "[" + host + "]"
	}
	return scheme + "://" + host, nil
}
