package books_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	books "tools.xdoubleu.com/apps/books/api"
)

func TestStandaloneScanStateReportsProgress(t *testing.T) {
	standalone := books.Standalone{Books: testApp}

	before := standalone.TestScanState()
	assert.Nil(t, before.Processed)
	assert.Nil(t, before.Total)

	standalone.TestReportScanProgress(4, 10, true)
	t.Cleanup(func() { standalone.TestReportScanProgress(0, 0, false) })

	during := standalone.TestScanState()
	require.NotNil(t, during.Processed)
	require.NotNil(t, during.Total)
	assert.Equal(t, 4, *during.Processed)
	assert.Equal(t, 10, *during.Total)

	standalone.TestReportScanProgress(0, 0, false)
	after := standalone.TestScanState()
	assert.Nil(t, after.Processed)
	assert.Nil(t, after.Total)
}
