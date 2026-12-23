package games_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/apps/games/api/internal/services"
)

type fakeStore struct {
	items      []services.StoreItem
	err        error
	reviews    int
	reviewsErr error
}

func (f fakeStore) SearchStore(context.Context, string) ([]services.StoreItem, error) {
	return f.items, f.err
}

func (f fakeStore) ReviewCount(context.Context, int) (int, error) {
	return f.reviews, f.reviewsErr
}

func TestFindGame(t *testing.T) {
	ctx := context.Background()
	const uid = "games-find-test-user"
	_, err := testDB.Exec(ctx, "DELETE FROM games.steam_games WHERE user_id = $1", uid)
	require.NoError(t, err)

	items := []services.StoreItem{
		{ID: 1, Name: "Outer Wilds - Echoes of the Eye", Type: "app", ImageURL: ""},
		{ID: 753640, Name: "Outer Wilds", Type: "app", ImageURL: "https://img/ow.jpg"},
	}
	testApp.TestSeeds().SetStore(t, fakeStore{
		items:      items,
		err:        nil,
		reviews:    4200,
		reviewsErr: nil,
	})

	m, err := testApp.FindGame(ctx, uid, "Outer Wilds")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.Equal(t, "753640", m.Ref)
	assert.Equal(t, "https://store.steampowered.com/app/753640", m.URL)
	assert.Equal(t, "https://img/ow.jpg", m.ImageURL)
	assert.False(t, m.Known)
	require.NotNil(t, m.Audience)
	assert.Equal(t, 4200, *m.Audience)

	_, err = testDB.Exec(ctx, `INSERT INTO games.steam_games (id, user_id, name)
		VALUES (753640, $1, 'Outer Wilds')`, uid)
	require.NoError(t, err)
	m, err = testApp.FindGame(ctx, uid, "Outer Wilds")
	require.NoError(t, err)
	assert.True(t, m.Known)
	assert.Nil(t, m.Audience, "a known game needs no review count")

	m, err = testApp.FindGame(ctx, uid, "Outer Wilds - Echoes of the Eye")
	require.NoError(t, err)
	require.NotNil(t, m, "the first hit")
	assert.Equal(t, "1", m.Ref)

	m, err = testApp.FindGame(ctx, uid, "Hades")
	require.NoError(t, err)
	assert.Nil(t, m)

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = testApp.FindGame(cancelled, uid, "Outer Wilds")
	require.Error(t, err)

	testApp.TestSeeds().SetStore(t, fakeStore{
		items: items, err: nil, reviews: 0, reviewsErr: errors.New("reviews down"),
	})
	m, err = testApp.FindGame(ctx, uid, "Outer Wilds - Echoes of the Eye")
	require.NoError(t, err, "a failed review count only leaves it out")
	assert.Nil(t, m.Audience)

	testApp.TestSeeds().SetStore(t, fakeStore{
		items: nil, err: errors.New("store down"), reviews: 0, reviewsErr: nil,
	})
	_, err = testApp.FindGame(ctx, uid, "Outer Wilds")
	require.ErrorContains(t, err, "store down")
}

type fakeStoreItems struct {
	apps []services.StoreApp
	err  error
}

func (f fakeStoreItems) GetWishlist(
	context.Context,
	string,
) (*services.WishlistResponse, error) {
	//nolint:exhaustruct //only the store items matter here
	return &services.WishlistResponse{}, nil
}

func (f fakeStoreItems) GetStoreItems(
	context.Context,
	[]int,
) ([]services.StoreApp, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.apps, nil
}

func TestFindGame_HashedImage(t *testing.T) {
	ctx := context.Background()
	const uid = "games-find-hashed-user"
	testApp.TestSeeds().SetStore(t, fakeStore{
		items: []services.StoreItem{{
			ID: 753640, Name: "Outer Wilds", Type: "app",
			ImageURL: "https://img/unhashed.jpg",
		}},
		err: nil, reviews: 0, reviewsErr: nil,
	})
	testApp.TestSeeds().
		SetStoreItems(t, fakeStoreItems{err: nil, apps: []services.StoreApp{{
			AppID: 753640,
			Name:  "Outer Wilds",
			Assets: services.StoreAssets{
				MainCapsule:  "d8d6/capsule_616x353.jpg",
				SmallCapsule: "c3b5/capsule_231x87.jpg",
				Header:       "079a/header.jpg",
			},
		}}})

	m, err := testApp.FindGame(ctx, uid, "Outer Wilds")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.Equal(t, "https://shared.cloudflare.steamstatic.com/store_item_assets/"+
		"steam/apps/753640/d8d6/capsule_616x353.jpg", m.ImageURL)

	// A failed lookup keeps the store-search image.
	testApp.TestSeeds().SetStoreItems(t, fakeStoreItems{
		apps: nil, err: errors.New("down"),
	})
	m, err = testApp.FindGame(ctx, uid, "Outer Wilds")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.Equal(t, "https://img/unhashed.jpg", m.ImageURL)

	// A response without the app also keeps it.
	testApp.TestSeeds().SetStoreItems(t, fakeStoreItems{apps: nil, err: nil})
	m, err = testApp.FindGame(ctx, uid, "Outer Wilds")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.Equal(t, "https://img/unhashed.jpg", m.ImageURL)
}

func TestFindGame_Wishlisted(t *testing.T) {
	ctx := context.Background()
	const uid = "games-find-wishlist-user"
	_, err := testDB.Exec(
		ctx,
		`INSERT INTO games.steam_wishlist (game_id, user_id, name)
		VALUES (753640, $1, 'Outer Wilds')`,
		uid,
	)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = testDB.Exec(
			ctx,
			"DELETE FROM games.steam_wishlist WHERE user_id = $1",
			uid,
		)
	})
	testApp.TestSeeds().SetStore(t, fakeStore{
		items: []services.StoreItem{
			{ID: 753640, Name: "Outer Wilds", Type: "app", ImageURL: ""},
		},
		err: nil, reviews: 1, reviewsErr: nil,
	})

	m, err := testApp.FindGame(ctx, uid, "Outer Wilds")
	require.NoError(t, err)
	require.NotNil(t, m)
	assert.True(t, m.Known)
	assert.Nil(t, m.Audience)
}
