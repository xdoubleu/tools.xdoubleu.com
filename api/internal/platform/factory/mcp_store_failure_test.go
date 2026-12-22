package factory_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/internal/models"
)

// hideTable renames a factory table away for the test, so reads of it fail.
func hideTable(t *testing.T, table string) {
	t.Helper()
	ctx := context.Background()
	_, err := testDB.Exec(ctx, "ALTER TABLE factory."+table+" RENAME TO "+table+"_gone")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, restoreErr := testDB.Exec(ctx,
			"ALTER TABLE factory."+table+"_gone RENAME TO "+table)
		require.NoError(t, restoreErr)
	})
}

func TestMCPToolsReportAStoreFailure(t *testing.T) {
	session := mcpSessionAs(t, asUser(models.RoleAgent))
	hideTable(t, "repos")
	hideTable(t, "routines")

	_, err := callTool(t, session, "factory_list_tasks",
		map[string]any{"repo_id": "owner/name"})
	assert.Error(t, err, "the repo lookup")
	_, err = callTool(t, session, "factory_list_routines", nil)
	assert.Error(t, err, "the routine listing")
}
