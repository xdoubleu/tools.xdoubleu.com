package services

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/factory/api/internal/domain"
)

// input builds a TaskInput with every field set.
func input(title, body string, p domain.Priority, labels []string) TaskInput {
	return TaskInput{Title: title, Body: body, Priority: p, Labels: labels, Status: ""}
}

func status(t *testing.T, err error) int {
	t.Helper()
	switch {
	case errors.Is(err, domain.ErrInvalid):
		return http.StatusBadRequest
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(err, domain.ErrConflict):
		return http.StatusConflict
	}
	require.Fail(t, "not a domain error", "%v", err)
	return 0
}

func TestNormaliseTitleBounds(t *testing.T) {
	_, err := normalise(input(strings.Repeat("a", maxTitleLen), "", "", nil))
	assert.NoError(t, err)
	_, err = normalise(input(strings.Repeat("a", maxTitleLen+1), "", "", nil))
	assert.Equal(t, http.StatusBadRequest, status(t, err))
	_, err = normalise(input(" \t", "", "", nil))
	assert.Equal(t, http.StatusBadRequest, status(t, err))
}

func TestNormaliseBodyBounds(t *testing.T) {
	_, err := normalise(input("x", strings.Repeat("a", maxBodyLen), "", nil))
	assert.NoError(t, err)
	_, err = normalise(input("x", strings.Repeat("a", maxBodyLen+1), "", nil))
	assert.Equal(t, http.StatusBadRequest, status(t, err))
}

func TestNormalisePriority(t *testing.T) {
	got, err := normalise(input("x", "", "", nil))
	require.NoError(t, err)
	assert.Equal(t, domain.PriorityP2, got.Priority)

	got, err = normalise(input("x", "", domain.PriorityP0, nil))
	require.NoError(t, err)
	assert.Equal(t, domain.PriorityP0, got.Priority)

	_, err = normalise(input("x", "", domain.PriorityInvalid, nil))
	assert.Equal(t, http.StatusBadRequest, status(t, err))
}

func TestNormaliseLabels(t *testing.T) {
	got, err := normalise(input("x", "", "", []string{" a ", "a", "", "b"}))
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, got.Labels)

	got, err = normalise(input("x", "", "", nil))
	require.NoError(t, err)
	assert.Equal(t, []string{}, got.Labels, "never nil, so the column stays an array")

	_, err = normalise(
		input("x", "", "", []string{strings.Repeat("a", maxLabelLen)}),
	)
	assert.NoError(t, err)
	_, err = normalise(input("x", "", "", []string{strings.Repeat("a", maxLabelLen+1)}))
	assert.Equal(t, http.StatusBadRequest, status(t, err))
}

func TestNormaliseLabelCountBounds(t *testing.T) {
	labels := func(n int) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = strings.Repeat("l", i+1)
		}
		return out
	}
	_, err := normalise(input("x", "", "", labels(maxLabels)))
	assert.NoError(t, err)
	_, err = normalise(input("x", "", "", labels(maxLabels+1)))
	assert.Equal(t, http.StatusBadRequest, status(t, err))
}

func TestNormaliseComment(t *testing.T) {
	got, err := normaliseComment("  hi  ")
	require.NoError(t, err)
	assert.Equal(t, "hi", got)

	_, err = normaliseComment("   ")
	assert.Equal(t, http.StatusBadRequest, status(t, err))

	_, err = normaliseComment(strings.Repeat("a", maxCommentLen))
	assert.NoError(t, err)
	_, err = normaliseComment(strings.Repeat("a", maxCommentLen+1))
	assert.Equal(t, http.StatusBadRequest, status(t, err))
}

func TestCheckMove(t *testing.T) {
	human := domain.Actor{
		Kind:    domain.ActorHuman,
		ID:      "u",
		Browser: true,
		Admin:   true,
		Via:     "",
	}
	mcp := domain.Actor{
		Kind:    domain.ActorHuman,
		ID:      "u",
		Browser: false,
		Admin:   true,
		Via:     "",
	}
	agent := domain.Actor{
		Kind:    domain.ActorAgent,
		ID:      "a",
		Browser: false,
		Admin:   false,
		Via:     "",
	}

	assert.NoError(t, checkMove(human, domain.StatusReady))
	assert.Equal(t, http.StatusForbidden, status(t, checkMove(agent, domain.StatusReady)))
	assert.NoError(t, checkMove(agent, domain.StatusTesting))
	assert.NoError(t, checkMove(mcp, domain.StatusReady))
	person := mcp
	person.Admin = false
	assert.Equal(t, http.StatusForbidden, status(t, checkMove(person, domain.StatusReady)))
	assert.NoError(t, checkMove(person, domain.StatusInProgress))
	assert.Equal(t, http.StatusBadRequest, status(t, checkMove(human, "")))
}
