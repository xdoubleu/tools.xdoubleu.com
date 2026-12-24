package steam

import (
	"context"
	"encoding/json"
	"fmt"

	"tools.xdoubleu.com/apps/games/api/internal/services"
)

func (client client) GetWishlist(
	ctx context.Context,
	steamID string,
) (*services.WishlistResponse, error) {
	var resp services.WishlistResponse

	err := client.sendRequestAPI(
		ctx,
		"IWishlistService/GetWishlist/v1",
		fmt.Sprintf("steamid=%s", steamID),
		&resp,
	)
	if err != nil {
		return nil, err
	}

	return &resp, nil
}

type storeItemsResponse struct {
	Response struct {
		StoreItems []services.StoreApp `json:"store_items"`
	} `json:"response"`
}

func (client client) GetStoreItems(
	ctx context.Context,
	appIDs []int,
) ([]services.StoreApp, error) {
	if len(appIDs) == 0 {
		return nil, nil
	}

	ids := make([]map[string]int, len(appIDs))
	for i, id := range appIDs {
		ids[i] = map[string]int{"appid": id}
	}
	input, err := json.Marshal(map[string]any{
		"ids":          ids,
		"context":      map[string]string{"language": "english", "country_code": "BE"},
		"data_request": map[string]any{"include_assets": true},
	})
	if err != nil {
		return nil, err
	}

	var resp storeItemsResponse
	err = client.sendRequestAPI(
		ctx,
		"IStoreBrowseService/GetItems/v1",
		"input_json="+string(input),
		&resp,
	)
	if err != nil {
		return nil, err
	}

	return resp.Response.StoreItems, nil
}
