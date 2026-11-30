package models_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

func verify(kind models.VerifyKind, signal, steps string) models.Verify {
	return models.Verify{Kind: kind, Signal: signal, Steps: steps}
}

func TestParseVerify(t *testing.T) {
	review := verify(models.VerifyReview, "", "")
	cases := map[string]models.Verify{
		"":                        review,
		"no line here":            review,
		"Verify: review":          review,
		"Verify: nonsense":        review,
		"Verify: owner: tap it":   verify(models.VerifyOwner, "", "tap it"),
		"a\nVerify: auto: job\nb": verify(models.VerifyAuto, "job", ""),
		"Verify: auto: routine:x": verify(models.VerifyAuto, "routine:x", ""),
		"Verify: owner: a\nVerify: auto: deploy": verify(
			models.VerifyAuto, "deploy", ""),
	}
	for outcome, want := range cases {
		assert.Equal(t, want, models.ParseVerify(outcome), outcome)
	}
}
