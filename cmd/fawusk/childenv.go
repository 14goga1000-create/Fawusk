package main

import (
	"os"
	"strings"
)

// childEnvWithoutSecrets returns the current environment without password
// variables so helper processes (browser, installer shell, update script)
// never inherit secrets supplied through the environment.
func childEnvWithoutSecrets() []string {
	env := os.Environ()
	out := make([]string, 0, len(env))
	for _, kv := range env {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		switch strings.ToUpper(name) {
		case "FAWUSK_PASSWORD", "FAWUSK_OUTPUT_PASSWORD", "FAWUSK_REPORT_PASSWORD":
			continue
		}
		out = append(out, kv)
	}
	return out
}
