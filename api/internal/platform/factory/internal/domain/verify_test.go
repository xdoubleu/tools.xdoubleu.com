package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/domain"
)

func verify(kind domain.VerifyKind, signal, steps string) domain.Verify {
	return domain.Verify{Kind: kind, Signal: signal, Steps: steps}
}

func TestParseVerify(t *testing.T) {
	review := verify(domain.VerifyReview, "", "")
	cases := map[string]domain.Verify{
		"":                        review,
		"no line here":            review,
		"Verify: review":          review,
		"Verify: nonsense":        review,
		"Verify: owner: tap it":   verify(domain.VerifyOwner, "", "tap it"),
		"a\nVerify: auto: job\nb": verify(domain.VerifyAuto, "job", ""),
		"Verify: auto: routine:x": verify(domain.VerifyAuto, "routine:x", ""),
		"Verify: owner: a\nVerify: auto: deploy": verify(
			domain.VerifyAuto, "deploy", ""),
	}
	for outcome, want := range cases {
		assert.Equal(t, want, domain.ParseVerify(outcome), outcome)
	}
}
