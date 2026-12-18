// Package actions runs host actions triggered from the piv-tray menu.
package actions

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// ReloadSSHAgent asks piv-ssh-agent to reload its cached certificates (SIGHUP).
func ReloadSSHAgent(ctx context.Context) error {
	if runtime.GOOS == "linux" {
		if sc, err := exec.LookPath("systemctl"); err == nil {
			if err := exec.CommandContext(ctx, sc, "--user", "reload", "piv-ssh-agent.service").Run(); err == nil { //nolint:gosec // fixed unit
				return nil
			}
		}
	}
	if pkill, err := exec.LookPath("pkill"); err == nil {
		if out, err := exec.CommandContext(ctx, pkill, "-HUP", "-x", "piv-ssh-agent").CombinedOutput(); err == nil { //nolint:gosec // fixed binary
			return nil
		} else {
			msg := strings.TrimSpace(string(out))
			if msg != "" {
				return fmt.Errorf("reload piv-ssh-agent: %w: %s", err, msg)
			}
			return fmt.Errorf("reload piv-ssh-agent: %w", err)
		}
	}
	return errors.New("could not find systemctl or pkill to reload piv-ssh-agent")
}

// LockScreen locks the active desktop session using customCmd or a platform default.
func LockScreen(ctx context.Context, customCmd string) error {
	if s := strings.TrimSpace(customCmd); s != "" {
		if runtime.GOOS == "windows" {
			return exec.CommandContext(ctx, "cmd", "/C", s).Run() //nolint:gosec // user command
		}
		return exec.CommandContext(ctx, "sh", "-c", s).Run() //nolint:gosec // user command
	}
	var candidates [][]string
	switch runtime.GOOS {
	case "linux":
		candidates = [][]string{
			{"loginctl", "lock-session"},
			{"gdbus", "call", "--session", "--dest", "org.gnome.ScreenSaver", "--object-path", "/org/gnome/ScreenSaver", "--method", "org.gnome.ScreenSaver.Lock"},
			{"xdg-screensaver", "lock"},
		}
	case "darwin":
		candidates = [][]string{{"pmset", "displaysleepnow"}}
	case "windows":
		candidates = [][]string{{"rundll32.exe", "user32.dll,LockWorkStation"}}
	}
	for _, c := range candidates {
		if path, err := exec.LookPath(c[0]); err == nil {
			return exec.CommandContext(ctx, path, c[1:]...).Run() //nolint:gosec // fixed candidate
		}
	}
	return errors.New("no screen-lock command found (set lock_command)")
}
