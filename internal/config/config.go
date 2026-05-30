package config

import (
	"os"
	"strings"
)

// Setup environment from file .env
func Setup(file string) error {
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}

	lines := strings.Split(string(data), "\n")
	for _, env := range lines {
		e := strings.SplitN(env, "=", 2)
		if len(e) >= 2 {
			os.Setenv(strings.TrimSpace(e[0]), strings.TrimSpace(e[1]))
		}
	}

	return nil
}
