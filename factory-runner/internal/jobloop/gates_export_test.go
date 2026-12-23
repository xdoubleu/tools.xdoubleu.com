package jobloop

// ParseGatesForTest returns a repo config's gate commands.
func ParseGatesForTest(text string) []string { return parseGates([]byte(text)) }

// GateExcerptForTest exposes gateExcerpt.
func GateExcerptForTest(output string, limit int) string {
	return gateExcerpt(output, limit)
}

// GateWhyForTest exposes gateWhy.
func GateWhyForTest(command, excerpt string) string { return gateWhy(command, excerpt) }

// ShortForTest exposes short.
func ShortForTest(s string) string { return short(s) }
