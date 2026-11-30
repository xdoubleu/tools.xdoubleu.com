package ward

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"tools.xdoubleu.com/wardcase/vm"
)

// Provider kinds.
const (
	KindOpenAICompatible = vm.ProviderOpenAICompatible
	KindAnthropic        = vm.ProviderAnthropic
)

// ProviderConfig is one model provider. Its keychain secret has its name, and the
// proxy serves it at /provider-<name>/.
type ProviderConfig struct {
	Name string `toml:"name"`
	// Kind is openai-compatible or anthropic.
	Kind string `toml:"kind"`
	URL  string `toml:"url"`
	// KeyHeader names the header the key goes in, for a provider that takes it other
	// than as a bearer. An anthropic-kind provider passes the VM's token through.
	KeyHeader string `toml:"key_header"`
}

// HarnessConfig is what one harness talks to.
type HarnessConfig struct {
	// Provider names a provider; empty means the harness's built-in one.
	Provider string `toml:"provider"`
	// Model is the model id, for a harness that needs one.
	Model string `toml:"model"`
}

// harnessKind is the provider kind a harness can use.
func harnessKind(name string) string {
	if name == Claude {
		return KindAnthropic
	}
	return KindOpenAICompatible
}

// defaultHarnessProvider is the provider a harness uses unless configured.
func defaultHarnessProvider(name string) string {
	return map[string]string{
		Claude: SecretAnthropic, OpenCode: SecretOpenRouter, Codex: SecretOpenAI,
		Gemini: SecretGemini, Hermes: SecretOpenRouter,
	}[name]
}

func builtinProviders() []ProviderConfig {
	return []ProviderConfig{
		{Name: SecretAnthropic, Kind: KindAnthropic, URL: "https://api.anthropic.com",
			KeyHeader: ""},
		{Name: SecretOpenRouter, Kind: KindOpenAICompatible,
			URL: "https://openrouter.ai/api", KeyHeader: ""},
		{Name: SecretOpenAI, Kind: KindOpenAICompatible, URL: "https://api.openai.com",
			KeyHeader: ""},
		{Name: SecretGemini, Kind: KindOpenAICompatible,
			URL: "https://generativelanguage.googleapis.com", KeyHeader: vm.GeminiKeyHeader},
	}
}

// Providers is the built-in providers, a configured one replacing the built-in of
// its name.
func (c Config) Providers() []ProviderConfig {
	out := builtinProviders()
	for _, p := range c.Provider {
		i := slices.IndexFunc(out, func(o ProviderConfig) bool { return o.Name == p.Name })
		if i < 0 {
			out = append(out, p)
		} else {
			out[i] = p
		}
	}
	return out
}

// HarnessProvider is the provider the harness name uses.
func (c Config) HarnessProvider(name string) (ProviderConfig, error) {
	want := c.Harness[name].Provider
	if want == "" {
		want = defaultHarnessProvider(name)
	}
	for _, p := range c.Providers() {
		if p.Name == want {
			return p, nil
		}
	}
	names := make([]string, 0, len(c.Providers()))
	for _, p := range c.Providers() {
		names = append(names, p.Name)
	}
	return ProviderConfig{}, fmt.Errorf("harness.%s: unknown provider %q (%s)", name,
		want, strings.Join(names, ", "))
}

// HarnessModel is the model the harness name uses; the legacy opencode.model
// stands for harness.opencode.model.
func (c Config) HarnessModel(name string) string {
	if name == OpenCode && c.OpenCode.Model != "" {
		return c.OpenCode.Model
	}
	return c.Harness[name].Model
}

// ValidSecret reports whether name is a secret wardcase uses: a provider's.
func (c Config) ValidSecret(name string) bool {
	return slices.ContainsFunc(c.Providers(), func(p ProviderConfig) bool {
		return p.Name == name
	})
}

func (c Config) validateProviders() error {
	seen := map[string]bool{}
	for _, p := range c.Provider {
		if !vm.MCPServerName(p.Name) {
			return fmt.Errorf("provider: %q is not a provider name (lower-case letters, "+
				"digits and dashes)", p.Name)
		}
		if seen[p.Name] {
			return fmt.Errorf("provider: %q is listed twice", p.Name)
		}
		seen[p.Name] = true
		if p.Kind != KindOpenAICompatible && p.Kind != KindAnthropic {
			return fmt.Errorf("provider %s: kind %q must be %s or %s", p.Name, p.Kind,
				KindOpenAICompatible, KindAnthropic)
		}
		if !httpsOrLoopback(p.URL) {
			return fmt.Errorf("provider %s: url %q must be https", p.Name, p.URL)
		}
	}
	return nil
}

func httpsOrLoopback(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.User == nil && u.Fragment == "" && secureURL(u)
}

// HarnessProblems lists the ordered harnesses that are not fully configured. They
// do not stop the config loading: only a job that uses one fails.
func (c Config) HarnessProblems() []string {
	var out []string
	for _, name := range []string{OpenCode, Hermes} {
		if slices.Contains(c.Order, name) && c.HarnessModel(name) == "" {
			out = append(out, fmt.Sprintf("harness.%s.model is empty: set a model id "+
				"like vendor/model", name))
		}
	}
	return out
}

// validateHarnesses checks each harness's provider, its kind and its model. An empty
// OpenCode or Hermes model is not an error here: it disables that harness only.
func (c Config) validateHarnesses() error {
	for name := range c.Harness {
		if !ValidHarness(name) {
			return fmt.Errorf("harness.%s: unknown harness (claude, opencode, codex, gemini "+
				"or hermes)", name)
		}
	}
	for _, name := range []string{Claude, OpenCode, Codex, Gemini, Hermes} {
		p, err := c.HarnessProvider(name)
		if err != nil {
			return err
		}
		if p.Kind != harnessKind(name) {
			return fmt.Errorf("harness.%s: provider %q is %s, but %s needs %s", name,
				p.Name, p.Kind, name, harnessKind(name))
		}
	}
	for _, name := range []string{OpenCode, Hermes} {
		model := c.HarnessModel(name)
		if model != "" && !vm.ValidModel(model) {
			return fmt.Errorf("harness.%s.model %q is not a model id (vendor/model)",
				name, model)
		}
	}
	return nil
}
