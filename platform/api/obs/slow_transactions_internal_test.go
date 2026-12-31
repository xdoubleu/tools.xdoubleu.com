package obs

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/platform/api/sentryapi"
)

func TestProtoSlowTransactionsSortsSlowestFirst(t *testing.T) {
	t.Parallel()

	stat := func(name string, p95 float64) sentryapi.TransactionStat {
		return sentryapi.TransactionStat{
			Transaction: name, Project: "api", P95DurationMs: p95, RequestCount: 1,
		}
	}
	got := protoSlowTransactions([]sentryapi.TransactionStat{
		stat("GET /games/api/progress", 900),
		stat("GET /books/api/library", 2000),
	})

	require.Len(t, got, 2)
	assert.Equal(t, "GET /books/api/library", got[0].GetTransaction())
	assert.Equal(t, "GET /games/api/progress", got[1].GetTransaction())
}
