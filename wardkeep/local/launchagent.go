package local

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"strconv"

	"tools.xdoubleu.com/wardkeep/runner"
)

// LaunchAgentLabel names the app's LaunchAgent.
const LaunchAgentLabel = "com.xdoubleu.wardkeep"

// LaunchAgentPath is the agent's plist under home.
func LaunchAgentPath(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", LaunchAgentLabel+".plist")
}

// LaunchAgentPlist keeps binary running from login, logging to logPath.
func LaunchAgentPlist(binary, logPath string) []byte {
	return fmt.Appendf(nil, `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key><array><string>%s</string></array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>StandardOutPath</key><string>%s</string>
	<key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, LaunchAgentLabel, html.EscapeString(binary),
		html.EscapeString(logPath), html.EscapeString(logPath))
}

// InstallLaunchAgent writes the agent's plist and starts it for uid's login
// session. The app then runs at every login and restarts if it stops.
func InstallLaunchAgent(
	ctx context.Context, exec runner.Execer, home, binary string, uid int,
) error {
	logDir := filepath.Join(home, "Library", "Logs")
	if err := os.MkdirAll(logDir, dirPerm); err != nil {
		return fmt.Errorf("create the log directory: %w", err)
	}
	path := LaunchAgentPath(home)
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return fmt.Errorf("create the LaunchAgents directory: %w", err)
	}
	plist := LaunchAgentPlist(binary, filepath.Join(logDir, "wardkeep.log"))
	if err := os.WriteFile(path, plist, filePerm); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	// A running copy must go first, or bootstrap would fail on the loaded label.
	_ = launchctl(ctx, exec, "bootout", domain(uid)+"/"+LaunchAgentLabel)
	return launchctl(ctx, exec, "bootstrap", domain(uid), path)
}

// UninstallLaunchAgent stops the agent and removes its plist; the board's data
// and Keychain items stay.
func UninstallLaunchAgent(
	ctx context.Context, exec runner.Execer, home string, uid int,
) error {
	_ = launchctl(ctx, exec, "bootout", domain(uid)+"/"+LaunchAgentLabel)
	if err := os.Remove(LaunchAgentPath(home)); err != nil &&
		!errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("remove the plist: %w", err)
	}
	return nil
}

func domain(uid int) string { return "gui/" + strconv.Itoa(uid) }

func launchctl(ctx context.Context, exec runner.Execer, args ...string) error {
	var out bytes.Buffer
	code, err := exec.Exec(ctx, append([]string{"launchctl"}, args...), nil, &out)
	if err != nil {
		return fmt.Errorf("launchctl %s: %w", args[0], err)
	}
	if code != 0 {
		return fmt.Errorf("launchctl %s: exit %d: %s", args[0], code, out.String())
	}
	return nil
}
