package mcp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/food/api/internal/foodtest"
)

const shoppinglistUserID = foodtest.UserID

func addShoppingItem(t *testing.T, name string, amount float64, unit string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{
		"name": name, "amount": amount, "unit": unit,
	})
	require.NoError(t, err)
	ts := httptest.NewServer(testRoutes())
	t.Cleanup(ts.Close)
	req, err := http.NewRequestWithContext(
		context.Background(), http.MethodPost, ts.URL+"/shopping", bytes.NewReader(raw),
	)
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, http.StatusCreated, res.StatusCode)
}

func createTestPlan(t *testing.T, name string) uuid.UUID {
	t.Helper()
	familyID, err := familyRepo.EnsureFamily(context.Background(), shoppinglistUserID)
	require.NoError(t, err)

	var id uuid.UUID
	err = testDB.QueryRow(context.Background(), `
		INSERT INTO mealplans.plans (owner_user_id, family_id, name)
		VALUES ($1, $2, $3) RETURNING id`,
		shoppinglistUserID, familyID, name,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func deletePlan(t *testing.T, planID uuid.UUID) {
	t.Helper()
	_, err := testDB.Exec(
		context.Background(),
		"DELETE FROM mealplans.plans WHERE id = $1",
		planID,
	)
	require.NoError(t, err)
}
