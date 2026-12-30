// Package plugin registers this repository's custom golangci-lint linters.
package plugin

import (
	"github.com/golangci/plugin-module-register/register"
	"golang.org/x/tools/go/analysis"
)

func init() {
	register.Plugin("xdoubleu", New)
}

// New returns the repository's custom linters.
func New(settings any) (register.LinterPlugin, error) {
	return &Plugin{}, nil
}

// Plugin bundles the custom linters.
type Plugin struct{}

// BuildAnalyzers returns the custom analyzers.
func (p *Plugin) BuildAnalyzers() ([]*analysis.Analyzer, error) {
	return []*analysis.Analyzer{goroutineAnalyzer, oneStructAnalyzer, wideTextAnalyzer, scalarSubqueryAnalyzer}, nil
}

// GetLoadMode returns the load mode required by the analyzers.
func (p *Plugin) GetLoadMode() string {
	return register.LoadModeSyntax
}
