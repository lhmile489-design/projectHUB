package domain

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

// Text trims a text field and checks its character count.
func Text(value string, min, max int) (string, error) {
	if min < 0 || max < min {
		return "", fmt.Errorf("invalid text length bounds %d-%d", min, max)
	}
	trimmed := strings.TrimSpace(value)
	length := utf8.RuneCountInString(trimmed)
	if length < min || length > max {
		return "", fmt.Errorf("text length %d is outside %d-%d", length, min, max)
	}
	return trimmed, nil
}

// HTTPURL accepts an http or https URL with a host and a character limit.
func HTTPURL(value string, max int) error {
	if max < 0 {
		return fmt.Errorf("invalid URL length limit %d", max)
	}
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fmt.Errorf("URL is empty")
	}
	if max > 0 && utf8.RuneCountInString(trimmed) > max {
		return fmt.Errorf("URL is longer than %d characters", max)
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("URL is invalid: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("URL scheme must be http or https")
	}
	if parsed.Host == "" {
		return fmt.Errorf("URL has no host")
	}
	return nil
}
