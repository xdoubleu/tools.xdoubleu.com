package ward

// providerLabel is the display name of a built-in provider, else its own name.
func providerLabel(provider string) string {
	if label, ok := map[string]string{
		SecretAnthropic: "Anthropic", SecretOpenRouter: "OpenRouter",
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
