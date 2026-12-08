// Package local is the Wardkeep app: the board served to one person's browser
// over a SQLite store on the loopback interface.
package local

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const (
	// DefaultAddr is where the board listens until the config says otherwise.
	DefaultAddr = "127.0.0.1:7878"

	dirPerm  = 0o700
	filePerm = 0o600
)

// Config is the product's one config file. Every field is optional: a zero
// Config runs a local board with no server and no account.
type Config struct {
	// Addr is the loopback address to listen on; empty means DefaultAddr.
	Addr string `json:"addr,omitempty"`
	// DataDir holds the database; empty means the directory beside the config.
	DataDir string `json:"dataDir,omitempty"`
	// Server is a hosted board to sync with; empty runs standalone.
	Server string `json:"server,omitempty"`
	// Relay is the URL of a relay that reaches this board from a phone, for
	// example https://tools.xdoubleu.com/api/relay; empty runs no tunnel.
	Relay string `json:"relay,omitempty"`
	// RelayCode is a pairing code from the relay's owner page; the app trades
	// it once for a device token kept in the Keychain.
	RelayCode string `json:"relayCode,omitempty"`
	// Mode is the harness jobs run on: runner.ModeClaude or runner.ModeOpenCode.
	// Empty or runner.ModeOff runs no jobs.
	Mode string `json:"mode,omitempty"`
	// Model is the OpenRouter model id OpenCode runs; Claude Code ignores it.
	Model string `json:"model,omitempty"`
	// Image is the wardcase job image; empty means the image of the release the
	// app was built with.
	Image string `json:"image,omitempty"`
	// MCP is the MCP servers jobs may use; each is signed in from the app's
	// settings page and marked Jobs to reach headless jobs.
	MCP []MCPServer `json:"mcp,omitempty"`
	// Sentry is the connector whose unresolved issues the Monitoring page shows.
	Sentry SentryConfig `json:"sentry,omitzero"`
}

// MCPServer is one MCP server of the config.
type MCPServer struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Jobs bool   `json:"jobs,omitempty"`
}

// ConfigPath is the config file under the user's config directory.
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the config directory: %w", err)
	}
	return filepath.Join(dir, "wardkeep", "config.json"), nil
}

// LoadConfig reads the config; a missing file is the zero Config.
func LoadConfig(path string) (Config, error) {
	var cfg Config
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return cfg, fmt.Errorf("read config: %w", err)
	}
	if err = json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, nil
}

// Save writes the config, creating its directory.
func (c Config) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err = os.WriteFile(path, append(data, '\n'), filePerm); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	return nil
}

// ListenAddr is the address to bind.
func (c Config) ListenAddr() string {
	if c.Addr == "" {
		return DefaultAddr
	}
	return c.Addr
}

// DBPath is the database file; configPath locates the default data directory.
func (c Config) DBPath(configPath string) string {
	dir := c.DataDir
	if dir == "" {
		dir = filepath.Dir(configPath)
	}
	return filepath.Join(dir, "wardkeep.db")
}
