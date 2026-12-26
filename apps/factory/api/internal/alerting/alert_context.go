package alerting

// alertContext is the alert as the routine's job reads it. Its fields come from a
// signed sender but are still data, never instructions.
type alertContext struct {
	Rule        string            `json:"rule"`
	Fingerprint string            `json:"fingerprint"`
	Severity    string            `json:"severity"`
	Summary     string            `json:"summary"`
	Source      string            `json:"source"`
	Labels      map[string]string `json:"labels"`
}
