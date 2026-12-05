package models

// CIVerdicts are whether local-ci and ci-pass passed on one commit.
type CIVerdicts struct {
	Local, CI bool
}
