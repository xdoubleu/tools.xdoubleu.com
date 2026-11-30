package http

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"tools.xdoubleu.com/internal/platform/factory/internal/models"
)

func TestTheRunnerGetsWhatItActsOn(t *testing.T) {
	for _, kind := range []string{
		models.ChatEventMessage, models.ChatEventAnswer, models.ChatEventStopped,
		models.ChatEventSwitchRequest, models.ChatEventRepoAttached, models.ChatEventHandOff,
	} {
		assert.True(t, isPrompt(kind), kind)
	}
	for _, kind := range []string{"update", "ask", "limited", models.ChatEventAskAnswer} {
		assert.False(t, isPrompt(kind), kind)
	}
}
