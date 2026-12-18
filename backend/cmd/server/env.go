package main

import (
	"bufio"
	"os"
	"strings"
)

// loadEnvFile reads a simple KEY=VALUE .env file and sets variables that are
// not already present (or are empty) in the process environment. Missing
// files are ignored. Existing non-empty environment variables take precedence.
func loadEnvFile(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	defer file.Close()

	loaded := false
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimSuffix(scanner.Text(), "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		value = parseEnvValue(strings.TrimSpace(value))
		if current, exists := os.LookupEnv(key); exists && current != "" {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return loaded, err
		}
		loaded = true
	}
	return loaded, scanner.Err()
}

func parseEnvValue(value string) string {
	if len(value) >= 2 {
		quote := value[0]
		if (quote == '"' || quote == '\'') && value[len(value)-1] == quote {
			inner := value[1 : len(value)-1]
			if quote == '"' {
				inner = strings.ReplaceAll(inner, `\n`, "\n")
				inner = strings.ReplaceAll(inner, `\"`, `"`)
			}
			return inner
		}
	}
	// Strip an unquoted inline comment introduced by whitespace + '#'.
	if idx := strings.Index(value, " #"); idx >= 0 {
		value = value[:idx]
	}
	return strings.TrimSpace(value)
}

// loadDotEnv checks the conventional .env locations for the backend process:
// the current working directory (backend/.env when run from backend) and
// backend/.env when launched from the repository root.
func loadDotEnv() {
	for _, path := range []string{".env", "backend/.env"} {
		loaded, err := loadEnvFile(path)
		if err != nil {
			continue
		}
		if loaded {
			return
		}
	}
}
