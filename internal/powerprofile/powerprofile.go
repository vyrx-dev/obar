// Package powerprofile shells out to powerprofilesctl on open and select only.
package powerprofile

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

var profileLine = regexp.MustCompile(`^([* ]+)([a-z0-9-]+):$`)

// List returns the profile names in powerprofilesctl's order and the current
// profile. It is called only when the popup opens.
func List() ([]string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "powerprofilesctl", "list").Output()
	if err != nil {
		return nil, "", fmt.Errorf("powerprofilesctl list: %w", err)
	}
	var profiles []string
	current := ""
	for _, line := range strings.Split(string(out), "\n") {
		m := profileLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[2]
		profiles = append(profiles, name)
		if strings.Contains(m[1], "*") {
			current = name
		}
	}
	if len(profiles) == 0 {
		return nil, "", fmt.Errorf("powerprofilesctl listed no profiles")
	}
	if current == "" {
		out, err := exec.CommandContext(ctx, "powerprofilesctl", "get").Output()
		if err == nil {
			current = strings.TrimSpace(string(out))
		}
	}
	return profiles, current, nil
}

// Set changes the active profile. It is called only when a row is selected.
func Set(name string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "powerprofilesctl", "set", name).CombinedOutput()
	if err != nil {
		return fmt.Errorf("powerprofilesctl set %s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}
