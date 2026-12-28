package main

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	observabilityv1 "tools.xdoubleu.com/gen/observability/v1"
	"tools.xdoubleu.com/gen/observability/v1/observabilityv1connect"
	"tools.xdoubleu.com/platform/api/domain"
)

func observabilityClient(
	t *testing.T,
) observabilityv1connect.ObservabilityServiceClient {
	t.Helper()
	ts := connectServer(t)
	return observabilityv1connect.NewObservabilityServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(ts.Client(), ts.URL, connecthttp.WithReadMaxBytes(0)),
		),
	)
}

func connectionsClient(
	t *testing.T,
) observabilityv1connect.ConnectionsServiceClient {
	t.Helper()
	ts := connectServer(t)
	return observabilityv1connect.NewConnectionsServiceClient(
		connect.NewClient(
			connecthttp.NewTransport(ts.Client(), ts.URL, connecthttp.WithReadMaxBytes(0)),
		),
	)
}

func TestObservabilityGetJobStats_AsAdmin(t *testing.T) {
	ctx := context.Background()
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	require.NoError(t, testApp.jobRunsRepo.Insert(ctx, domain.JobRun{
		JobID:      "steam",
		StartedAt:  time.Now(),
		DurationMs: 500,
		Success:    true,
		Error:      "",
	}))
	require.NoError(t, testApp.jobRunsRepo.Insert(ctx, domain.JobRun{
		JobID:      "steam",
		StartedAt:  time.Now(),
		DurationMs: 700,
		Success:    false,
		Error:      "boom",
	}))

	client := observabilityClient(t)
	req := &observabilityv1.GetJobStatsRequest{WindowDays: 7}
	resp, err := client.GetJobStats(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)

	var steam *observabilityv1.JobStat
	for _, s := range resp.Stats {
		if s.JobId == "steam" {
			steam = s
		}
	}
	require.NotNil(t, steam)
	assert.GreaterOrEqual(t, steam.TotalRuns, int64(2))
	assert.GreaterOrEqual(t, steam.FailedRuns, int64(1))
	assert.NotEmpty(t, resp.RecentRuns)
}

func TestObservabilityGetJobStats_NonAdmin(t *testing.T) {
	demoteToUser(t)
	client := observabilityClient(t)
	req := &observabilityv1.GetJobStatsRequest{WindowDays: 7}
	_, err := client.GetJobStats(withCookies(context.Background(), accessToken), req)
	requirePermissionDenied(t, err)
}

func TestObservabilityGetUsageStats_AsAdmin(t *testing.T) {
	ctx := context.Background()
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	require.NoError(t, testApp.usageRepo.Flush(ctx, []domain.UsageEntry{
		{Day: time.Now(), App: "books", Endpoint: "root", Count: 3, Bytes: 300},
	}))

	client := observabilityClient(t)
	req := &observabilityv1.GetUsageStatsRequest{WindowDays: 7}
	resp, err := client.GetUsageStats(withCookies(context.Background(), accessToken), req)
	require.NoError(t, err)
	assert.NotEmpty(t, resp.Entries)
	assert.NotContains(t, resp.UnusedApps, "books")
	assert.Contains(t, resp.UnusedApps, "food")
}

func TestObservabilityGetUsageStats_NonAdmin(t *testing.T) {
	demoteToUser(t)
	client := observabilityClient(t)
	req := &observabilityv1.GetUsageStatsRequest{WindowDays: 7}
	_, err := client.GetUsageStats(withCookies(context.Background(), accessToken), req)
	requirePermissionDenied(t, err)
}

func TestObservabilityGetStorageStats_AsAdmin(t *testing.T) {
	ctx := context.Background()
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	require.NoError(t, testApp.storageRepo.Insert(ctx, domain.StorageSnapshot{
		ScannedAt:            time.Now(),
		TotalSizeBytes:       1234,
		ObjectCount:          5,
		OrphanSizeBytes:      100,
		OrphanCount:          1,
		StaleUploadSizeBytes: 0,
		StaleUploadCount:     0,
		PrefixBreakdown: []domain.PrefixStat{
			{Prefix: "books", SizeBytes: 1234, Count: 5},
		},
		OrphanKeys:             []string{"books/b1/orphan.epub"},
		DeletedOrphanSizeBytes: 50,
		DeletedOrphanCount:     1,
	}))

	client := observabilityClient(t)
	req := &observabilityv1.GetStorageStatsRequest{}
	resp, err := client.GetStorageStats(
		withCookies(context.Background(), accessToken),
		req,
	)
	require.NoError(t, err)
	require.NotNil(t, resp.Latest)
	assert.Equal(t, int64(1234), resp.Latest.TotalSizeBytes)
	assert.NotEmpty(t, resp.Latest.PrefixBreakdown)
	assert.Equal(t, []string{"books/b1/orphan.epub"}, resp.Latest.OrphanKeys)
	assert.Equal(t, int64(1), resp.Latest.DeletedOrphanCount)
	assert.Equal(t, int64(50), resp.Latest.DeletedOrphanSizeBytes)
}

func TestObservabilityTriggerStorageScan_NonAdmin(t *testing.T) {
	demoteToUser(t)
	client := observabilityClient(t)
	req := &observabilityv1.TriggerStorageScanRequest{}
	_, err := client.TriggerStorageScan(
		withCookies(context.Background(), accessToken),
		req,
	)
	requirePermissionDenied(t, err)
}

// It would delete the books that were added since Books left.
func TestObservabilityTriggerStorageScan_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	client := observabilityClient(t)
	req := &observabilityv1.TriggerStorageScanRequest{}
	_, err := client.TriggerStorageScan(
		withCookies(context.Background(), accessToken),
		req,
	)
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err))
}

func TestObservabilityGetDatabaseStats_AsAdmin(t *testing.T) {
	promoteToAdmin(t)
	t.Cleanup(func() { demoteToUser(t) })

	client := observabilityClient(t)
	req := &observabilityv1.GetDatabaseStatsRequest{}
	resp, err := client.GetDatabaseStats(
		withCookies(context.Background(), accessToken),
		req,
	)
	require.NoError(t, err)
	assert.Positive(t, resp.TotalSizeBytes)

	var hasGlobal bool
	for _, s := range resp.Schemas {
		if s.Name == "global" {
			hasGlobal = true
		}
	}
	assert.True(t, hasGlobal)
}

func TestObservabilityGetDatabaseStats_NonAdmin(t *testing.T) {
	demoteToUser(t)
	client := observabilityClient(t)
	req := &observabilityv1.GetDatabaseStatsRequest{}
	_, err := client.GetDatabaseStats(withCookies(context.Background(), accessToken), req)
	requirePermissionDenied(t, err)
}

func requirePermissionDenied(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	var connectErr *connect.Error
	require.ErrorAs(t, err, &connectErr)
	assert.Equal(t, connect.CodePermissionDenied, connectErr.Code())
}
