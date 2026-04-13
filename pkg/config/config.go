// Package config provides a tiny, dependency-free environment-variable
// configuration loader. Each service composes the values it needs at startup
// using these helpers; we deliberately avoid struct-tag based loaders so the
// composition root remains explicit and easy to grep.
package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// String returns the value of env key, or def if unset/empty.
func String(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return def
}

// MustString returns the value of env key or panics if unset/empty.
// Use only at startup, in main(), for values without sensible defaults.
func MustString(key string) string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		panic("config: required env var not set: " + key)
	}
	return v
}

// Int returns the value of env key parsed as int, or def on error/missing.
func Int(key string, def int) int {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// Duration parses an env var with time.ParseDuration semantics ("250ms", "5s").
func Duration(key string, def time.Duration) time.Duration {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

// Bool accepts 1/true/yes/on (case-insensitive) as true.
func Bool(key string, def bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return def
	}
	switch strings.ToLower(v) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return def
}

// CSV returns a comma-separated env var as a trimmed slice.
func CSV(key string) []string {
	v, ok := os.LookupEnv(key)
	if !ok || v == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if s := strings.TrimSpace(p); s != "" {
			out = append(out, s)
		}
	}
	return out
}