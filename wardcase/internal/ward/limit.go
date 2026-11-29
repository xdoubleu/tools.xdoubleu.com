package ward

import "slices"

// providerLabel is the display name of a built-in provider, else its own name.
func providerLabel(provider string) string {
	if label, ok := map[string]string{
		SecretAnthropic: "Anthropic", SecretOpenRouter: "OpenRouter",
		SecretOpenAI: "OpenAI", SecretGemini: "Gemini",
	}[provider]; ok {
		return label
	}
	return provider
}

// providerOf is the name of the provider a harness uses, or its own name when
// the config has none for it.
func (c Config) providerOf(harness string) string {
	if p, err := c.HarnessProvider(harness); err == nil {
		return p.Name
	}
	return harness
}

// LimitMessage says which provider ran out, in words for the user.
func LimitMessage(provider string) string {
	if provider == SecretOpenRouter {
		return providerLabel(provider) + " is out of credits"
	}
	return providerLabel(provider) + " hit its usage limit"
}

// nextOff is the harness after name in Order whose provider is not in spent and
// which accepts (nil accepts all), or "" when none is left.
func (c Config) nextOff(name string, spent []string, accept func(string) bool) string {
	for next := c.next(name); next != ""; next = c.next(next) {
		if slices.Contains(spent, c.providerOf(next)) {
			continue
		}
		if accept == nil || accept(next) {
			return next
		}
	}
	return ""
}
