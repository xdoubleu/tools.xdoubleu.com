package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"tools.xdoubleu.com/wardcase/vm"
)

const (
	// DefaultServer is the API root the runner talks to.
	DefaultServer = "https://tools.xdoubleu.com/api"

	// DefaultImage is the base image `make image` builds.
	DefaultImage = vm.ImageRepo + ":dev"

	// DefaultMaxJobs is how many jobs run at once until `config max-jobs` says
	// otherwise; MaxJobsLimit is the most it allows.
	DefaultMaxJobs = 2
	MaxJobsLimit   = 8

	dirPerm  = 0o700
	filePerm = 0o600
)

// imagePattern is an image reference that cannot be read as a flag.
var imagePattern = regexp.MustCompile(
	`^[A-Za-z0-9][A-Za-z0-9._/:@-]*$`,
)

// Config is the runner's own, local trust: the server can't change it.
type Config struct {
	Server string   `json:"server"`
	Repos  []string `json:"repos"`
	// Image is the job image; empty means DefaultImage.
	Image string `json:"image,omitempty"`
	// DataDir holds the mirrors, clones and sessions; empty means DefaultDataDir.
	DataDir string `json:"dataDir,omitempty"`
	// GoModCache and NPMCache are mounted read-only into the VM, which has no
	// registry access; empty means the job gets none.
	GoModCache string `json:"goModCache,omitempty"`
	NPMCache   string `json:"npmCache,omitempty"`
	// BotEmail is the author email of a job's commits; empty means DefaultBotEmail.
	BotEmail string `json:"botEmail,omitempty"`
	// Mode is the harness this Mac runs jobs on: ModeClaude, ModeOpenCode, or
	// ModeOff (also the empty default), which claims nothing.
	Mode string `json:"mode,omitempty"`
	// OnLimit is what a Claude usage limit does: OnLimitWait (also the empty
	// default) holds claims until it resets; OnLimitFallback falls back for every
	// job, OnLimitRoutines for routines only. Both need FallbackModel.
	OnLimit string `json:"onLimit,omitempty"`
	// FallbackModel is the OpenRouter model id OpenCode runs, as this Mac's mode or
	// as Claude's on-limit fallback; empty is unset.
	FallbackModel string `json:"fallbackModel,omitempty"`
	// RoutineModel and RoutineURL, both set, run routine jobs on OpenCode against
	// that openai-compatible server (provider "local"), whatever the mode.
	RoutineModel string `json:"routineModel,omitempty"`
	RoutineURL   string `json:"routineURL,omitempty"`
	// MaxJobs is how many jobs run at once, one VM each; 0 means DefaultMaxJobs.
	MaxJobs int `json:"maxJobs,omitempty"`
	// ChatOrder is the harnesses a chat may move to at a usage limit, in turn after
	// the one it runs on; codex is never offered, and harnesses without an ACP
	// server are skipped. Empty offers nothing.
	ChatOrder []string `json:"chatOrder,omitempty"`
}

// emailPattern is a plain address, nothing a commit header could be bent by. Brackets
// are allowed for an App's "<id>+<slug>[bot]" noreply address.
var emailPattern = regexp.MustCompile(
	`^[A-Za-z0-9._+\[\]-]+@[A-Za-z0-9.-]+$`,
)

// AuthorEmail is the address job commits carry.
func (c Config) AuthorEmail() string {
	if c.BotEmail == "" {
		return DefaultBotEmail
	}
	return c.BotEmail
}

// SetBotEmail chooses the commit author address.
func (c *Config) SetBotEmail(email string) error {
	if !emailPattern.MatchString(email) {
		return fmt.Errorf("%q is not an email address", email)
	}
	c.BotEmail = email
	return nil
}

// JobImage is the image jobs run in: an explicit config override, else the dev
// image (documents and the `config show` display).
func (c Config) JobImage() string {
	return c.ReleaseImage(DevRelease)
}

// ReleaseImage is the image a job runs for a release: an explicit config
// override wins; otherwise wardcase's base image of that version, or the dev image
// for a dev build (no version).
func (c Config) ReleaseImage(release string) string {
	if c.Image != "" {
		return c.Image
	}
	if release == "" || release == DevRelease {
		return DefaultImage
	}
	return vm.ImageRef(release)
}

// JobImageAutoDownload reports whether the implicit image a release needs should
// be pulled from GHCR: never for an explicit config override or a
// dev build, which need a local `make image` instead.
func (c Config) JobImageAutoDownload(release string) bool {
	return c.Image == "" && release != "" && release != DevRelease
}

// DefaultDataDir is where job data lives under homeDir.
func DefaultDataDir(homeDir string) string {
	return filepath.Join(homeDir, "Library", "Application Support", "factory-runner",
		"data")
}

// DataPath is the data directory, or the default under homeDir.
func (c Config) DataPath(homeDir string) string {
	if c.DataDir == "" {
		return DefaultDataDir(homeDir)
	}
	return c.DataDir
}

// SetImage chooses the job image.
func (c *Config) SetImage(ref string) error {
	if !imagePattern.MatchString(ref) {
		return fmt.Errorf("%q is not an image reference", ref)
	}
	c.Image = ref
	return nil
}

// SetDir sets one of the directories: "data", "gocache" or "npmcache". It must be
// an absolute path the VM's mount option can carry.
func (c *Config) SetDir(which, dir string) error {
	if !filepath.IsAbs(dir) || strings.ContainsAny(dir, ",\n\r") {
		return fmt.Errorf("%q must be an absolute path without commas", dir)
	}
	dir = filepath.Clean(dir)
	switch which {
	case "data":
		c.DataDir = dir
	case "gocache":
		c.GoModCache = dir
	case "npmcache":
		c.NPMCache = dir
	default:
		return fmt.Errorf("unknown directory %q", which)
	}
	return nil
}

// ConfigPath is where the config lives under homeDir.
func ConfigPath(homeDir string) string {
	return filepath.Join(
		homeDir,
		"Library",
		"Application Support",
		"factory-runner",
		"config.json",
	)
}

// LoadConfig reads the config; a missing file is the default one.
func LoadConfig(path string) (Config, error) {
	cfg := Config{
		Server:     DefaultServer,
		Repos:      []string{},
		Image:      "",
		DataDir:    "",
		GoModCache: "",
		NPMCache:   "",
		BotEmail:   "",
		Mode:       "",
		MaxJobs:    0,
		OnLimit:    "",

		FallbackModel: "",
		RoutineModel:  "",
		RoutineURL:    "",
		ChatOrder:     nil,
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err = json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	if cfg.Server == "" {
		cfg.Server = DefaultServer
	}
	return cfg, nil
}

// Save writes the config, owner-only.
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

// AddRepo allows a repo; adding one twice is a no-op.
func (c *Config) AddRepo(repo string) error {
	if !ValidRepo(repo) {
		return fmt.Errorf("%q is not owner/name", repo)
	}
	for _, r := range c.Repos {
		if strings.EqualFold(r, repo) {
			return nil
		}
	}
	c.Repos = append(c.Repos, repo)
	slices.Sort(c.Repos)
	return nil
}

// RemoveRepo drops a repo from the allowlist and reports whether it was there.
func (c *Config) RemoveRepo(repo string) bool {
	before := len(c.Repos)
	c.Repos = slices.DeleteFunc(c.Repos, func(r string) bool {
		return strings.EqualFold(r, repo)
	})
	return len(c.Repos) < before
}

// SetServer points the runner at another API root. Only https is accepted,
// except for loopback so it can be tried against a local api.
func (c *Config) SetServer(raw string) error {
	if !secureServer(raw) {
		return fmt.Errorf("server %q must be an https URL (http only for localhost)", raw)
	}
	c.Server = strings.TrimRight(raw, "/")
	return nil
}

func secureServer(raw string) bool {
	if strings.HasPrefix(raw, "https://") && len(raw) > len("https://") {
		return true
	}
	for _, host := range []string{"localhost", "127.0.0.1"} {
		if raw == "http://"+host || strings.HasPrefix(raw, "http://"+host+":") ||
			strings.HasPrefix(raw, "http://"+host+"/") {
			return true
		}
	}
	return false
}

// MigrateMode turns on a paired Mac whose config predates the mode setting. An
// existing config with no mode was never asked, and reading it as off would stop a
// working runner after a self-update; an explicit off is kept. It reports whether it
// changed the file. Call it only once the Mac is paired.
func MigrateMode(path string) (bool, error) {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	cfg, err := LoadConfig(path)
	if err != nil || cfg.Mode != "" {
		return false, err
	}
	cfg.Mode = ModeClaude
	return true, cfg.Save(path)
}

// EffectiveMode is ModeClaude, ModeOpenCode or ModeOff; anything unset or unknown
// is off.
func (c Config) EffectiveMode() string {
	switch c.Mode {
	case ModeClaude:
		return ModeClaude
	case ModeOpenCode:
		return ModeOpenCode
	}
	return ModeOff
}

// EffectiveOnLimit is OnLimitFallback, OnLimitRoutines or, for anything else,
// OnLimitWait.
func (c Config) EffectiveOnLimit() string {
	if c.OnLimit == OnLimitFallback || c.OnLimit == OnLimitRoutines {
		return c.OnLimit
	}
	return OnLimitWait
}

// SetOnLimit chooses what a usage limit does.
func (c *Config) SetOnLimit(v string) error {
	if v != OnLimitWait && v != OnLimitFallback && v != OnLimitRoutines {
		return fmt.Errorf("on-limit %q must be wait, fallback or routines", v)
	}
	if v != OnLimitWait && c.FallbackModel == "" {
		return fmt.Errorf("on-limit %s needs a fallback-model first", v)
	}
	c.OnLimit = v
	return nil
}

// ClearFallbackModel is the fallback-model argument that unsets it.
const ClearFallbackModel = "none"

// SetFallbackModel sets the OpenRouter model id OpenCode runs; ClearFallbackModel
// unsets it, which on-limit fallback and mode opencode refuse.
func (c *Config) SetFallbackModel(v string) error {
	if v == ClearFallbackModel {
		if c.EffectiveOnLimit() != OnLimitWait {
			return errors.New("fallback-model cannot be cleared while on-limit falls back")
		}
		if c.EffectiveMode() == ModeOpenCode {
			return errors.New("fallback-model cannot be cleared while the mode is opencode")
		}
		c.FallbackModel = ""
		return nil
	}
	if !validModel(v) {
		return fmt.Errorf("fallback-model %q is not a valid model id", v)
	}
	c.FallbackModel = v
	return nil
}

// LocalProvider is the proxy route routine jobs reach the local model through.
const LocalProvider = "local"

// LocalRoutines reports whether routine jobs run on the local provider.
func (c Config) LocalRoutines() bool {
	return c.RoutineModel != "" && c.RoutineURL != ""
}

// SetRoutineModel sets the local model routine jobs run on; ClearFallbackModel
// unsets it.
func (c *Config) SetRoutineModel(v string) error {
	if v == ClearFallbackModel {
		c.RoutineModel = ""
		return nil
	}
	if !validModel(v) {
		return fmt.Errorf("routine-model %q is not a valid model id", v)
	}
	c.RoutineModel = v
	return nil
}

// SetRoutineURL sets the openai-compatible server routine jobs run on: https, or
// http on loopback. ClearFallbackModel unsets it.
func (c *Config) SetRoutineURL(v string) error {
	if v == ClearFallbackModel {
		c.RoutineURL = ""
		return nil
	}
	u, err := url.Parse(v)
	if err != nil || u.Host == "" || u.User != nil {
		return fmt.Errorf("routine-url %q is not a URL", v)
	}
	ip := net.ParseIP(u.Hostname())
	loopback := u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback())
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback) {
		return fmt.Errorf("routine-url %q must be https, or http on loopback", v)
	}
	c.RoutineURL = strings.TrimSuffix(v, "/")
	return nil
}

// EffectiveMaxJobs is how many jobs run at once.
func (c Config) EffectiveMaxJobs() int {
	if c.MaxJobs < 1 {
		return DefaultMaxJobs
	}
	return min(c.MaxJobs, MaxJobsLimit)
}

// SetMaxJobs sets how many jobs run at once.
func (c *Config) SetMaxJobs(n int) error {
	if n < 1 || n > MaxJobsLimit {
		return fmt.Errorf("max-jobs %d must be from 1 to %d", n, MaxJobsLimit)
	}
	c.MaxJobs = n
	return nil
}

// SetMode chooses the harness this Mac runs jobs on. OpenCode needs the OpenRouter
// model it runs on.
func (c *Config) SetMode(mode string) error {
	switch mode {
	case ModeOff, ModeClaude:
	case ModeOpenCode:
		if c.FallbackModel == "" {
			return errors.New("mode opencode needs a fallback-model first")
		}
	default:
		return fmt.Errorf("mode %q must be off, claude or opencode", mode)
	}
	c.Mode = mode
	return nil
}
