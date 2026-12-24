package factory_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/domain"
)

// signalKeys are the "source:external_id" of each signal on a task response.
func signalKeys(t *testing.T, detail map[string]any) []string {
	t.Helper()
	raw := at(t, detail, "task", "signals")
	list, ok := raw.([]any)
	require.True(t, ok)
	out := []string{}
	for _, s := range list {
		m, isMap := s.(map[string]any)
		require.True(t, isMap)
		source, _ := m["source"].(string)
		external, _ := m["externalId"].(string)
		out = append(out, source+":"+external)
	}
	return out
}

func TestATaskRecordsTheSourceEventsInItsText(t *testing.T) {
	browserClient(t)
	session := mcpSessionAs(t, asUser(domain.RoleAgent))
	repo := seededRepoID(t)

	created, err := callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": repo, "title": "Fix the 500",
		"body": "Sentry: https://xdoubleu.sentry.io/issues/4501/ and a " +
			"Dependabot alert https://github.com/xdoubleu/tools.xdoubleu.com/" +
			"security/dependabot/7",
	})
	require.NoError(t, err)
	id := str(t, created, "task", "id")

	detail, err := callTool(t, session, "factory_get_task", map[string]any{"id": id})
	require.NoError(t, err)
	want := []string{"sentry:4501", "dependabot:xdoubleu/tools.xdoubleu.com#7"}
	assert.ElementsMatch(t, want, signalKeys(t, detail))
	assert.Equal(t, "open", str(t, detail, "task", "signals", 0, "state"))

	// A source event mentioned only in a comment counts too.
	_, err = callTool(t, session, "factory_comment_task", map[string]any{
		"task_id": id,
		"body":    "seen again as https://xdoubleu.sentry.io/issues/4502/",
	})
	require.NoError(t, err)

	// A task with no source event shares the board but never the filter.
	_, err = callTool(t, session, "factory_create_task", map[string]any{
		"repo_id": repo, "title": "No source event",
	})
	require.NoError(t, err)

	titles := func(signal string) []string {
		out, listErr := callTool(t, session, "factory_list_tasks",
			map[string]any{"signal": signal})
		require.NoError(t, listErr)
		found := []string{}
		tasks, ok := at(t, out, "tasks").([]any)
		if !ok {
			return found
		}
		for _, task := range tasks {
			m, isMap := task.(map[string]any)
			require.True(t, isMap)
			title, _ := m["title"].(string)
			found = append(found, title)
		}
		return found
	}

	assert.Equal(t, []string{"Fix the 500"}, titles("sentry"))
	assert.Equal(t, []string{"Fix the 500"}, titles("sentry:4501"))
	assert.Equal(t, []string{"Fix the 500"}, titles("4502"), "an id from a comment")
	assert.Equal(t, []string{"Fix the 500"}, titles("dependabot"))
	assert.Empty(t, titles("secret_scanning"))
}
