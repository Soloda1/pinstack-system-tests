package gateway_feed

import (
	"encoding/json"
	"net/http"
	"os"
	"testing"

	"github.com/Soloda1/pinstack-system-tests/config"
	"github.com/Soloda1/pinstack-system-tests/internal/client"
	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
	"github.com/Soloda1/pinstack-system-tests/internal/logger"
	"github.com/stretchr/testify/require"
)

var (
	cfg *config.Config
	log *logger.Logger
)

func TestMain(m *testing.M) {
	cfg = config.MustLoad("../../../../config")
	log = logger.New(cfg.Env)
	os.Exit(m.Run())
}

type feedAccount struct {
	id  int64
	api *client.Client
}

func registerFeedAccount(t *testing.T) feedAccount {
	t.Helper()
	api := client.NewClient(cfg, log)
	registration := fixtures.GenerateRegisterRequest()
	tokens, err := client.NewAuthClient(api).Register(*registration)
	require.NoError(t, err)
	require.NotEmpty(t, tokens.AccessToken)
	api.SetToken(tokens.AccessToken)

	users := client.NewUserClient(api)
	user, err := users.GetUserByUsername(registration.Username)
	require.NoError(t, err)
	if cfg.Test.Cleanup {
		t.Cleanup(func() {
			if err := users.DeleteUser(user.ID); err != nil {
				t.Errorf("clean up user %d: %v", user.ID, err)
			}
		})
	}
	return feedAccount{id: user.ID, api: api}
}

func publish(t *testing.T, author feedAccount) *fixtures.CreatePostResponse {
	t.Helper()
	posts := client.NewPostClient(author.api)
	post, err := posts.CreatePost(*fixtures.GenerateCreatePostRequest())
	require.NoError(t, err)
	if cfg.Test.Cleanup {
		t.Cleanup(func() {
			if err := posts.DeletePost(post.ID); err != nil {
				t.Errorf("clean up post %d: %v", post.ID, err)
			}
		})
	}
	return post
}

func follow(t *testing.T, viewer, author feedAccount) {
	t.Helper()
	relations := client.NewRelationClient(viewer.api)
	_, err := relations.Follow(author.id)
	require.NoError(t, err)
	if cfg.Test.Cleanup {
		t.Cleanup(func() {
			if _, err := relations.Unfollow(author.id); err != nil {
				t.Errorf("clean up following %d: %v", author.id, err)
			}
		})
	}
}

// Use the HTTP response directly when the status or JSON envelope is under test.
func requestFeed(t *testing.T, api *client.Client, query string, status int) map[string]json.RawMessage {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, api.BaseURL+"/v1/feed"+query, nil)
	require.NoError(t, err)
	if token := api.GetToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := api.HTTPClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	require.Equal(t, status, res.StatusCode)

	var envelope struct {
		Status  int                        `json:"status"`
		Data    map[string]json.RawMessage `json:"data"`
		Message string                     `json:"message"`
	}
	require.NoError(t, json.NewDecoder(res.Body).Decode(&envelope))
	require.Equal(t, status, envelope.Status)
	if status >= 400 {
		require.NotEmpty(t, envelope.Message)
		require.Nil(t, envelope.Data)
	}
	return envelope.Data
}

func TestFeedRequiresAccessToken(t *testing.T) {
	api := client.NewClient(cfg, log)
	requestFeed(t, api, "", http.StatusUnauthorized)
	api.SetToken("invalid-token")
	requestFeed(t, api, "", http.StatusUnauthorized)
}

func TestFeedEmptyAndInvalidPagination(t *testing.T) {
	viewer := registerFeedAccount(t)
	author := registerFeedAccount(t)
	publish(t, viewer)

	data := requestFeed(t, viewer.api, "", http.StatusOK)
	require.JSONEq(t, "[]", string(data["posts"]))
	require.JSONEq(t, "null", string(data["next_cursor"]))

	follow(t, viewer, author)
	data = requestFeed(t, viewer.api, "", http.StatusOK)
	require.JSONEq(t, "[]", string(data["posts"]))
	require.JSONEq(t, "null", string(data["next_cursor"]))

	for _, query := range []string{"?limit=0", "?limit=-1", "?limit=101", "?limit=abc", "?limit=1&limit=2", "?cursor=bad", "?cursor="} {
		t.Run(query, func(t *testing.T) {
			requestFeed(t, viewer.api, query, http.StatusBadRequest)
		})
	}
}

func TestFeedPagesStayStableAfterNewPost(t *testing.T) {
	viewer := registerFeedAccount(t)
	firstAuthor := registerFeedAccount(t)
	secondAuthor := registerFeedAccount(t)
	outsider := registerFeedAccount(t)
	older := publish(t, firstAuthor)
	newer := publish(t, secondAuthor)
	publish(t, outsider)
	publish(t, viewer)
	follow(t, viewer, firstAuthor)
	follow(t, viewer, secondAuthor)

	feed := client.NewFeedClient(viewer.api)
	first, err := feed.ListFeed(1, "")
	require.NoError(t, err)
	require.Len(t, first.Posts, 1)
	require.Equal(t, newer.ID, first.Posts[0].ID)
	require.Equal(t, secondAuthor.id, first.Posts[0].Author.ID)
	require.NotNil(t, first.NextCursor)
	require.NotEmpty(t, *first.NextCursor)

	inserted := publish(t, secondAuthor)
	last, err := feed.ListFeed(1, *first.NextCursor)
	require.NoError(t, err)
	require.Len(t, last.Posts, 1)
	require.Equal(t, older.ID, last.Posts[0].ID)
	require.Equal(t, firstAuthor.id, last.Posts[0].Author.ID)
	require.Nil(t, last.NextCursor)

	refreshed, err := feed.ListFeed(0, "")
	require.NoError(t, err)
	require.Len(t, refreshed.Posts, 3)
	require.Equal(t, []int64{inserted.ID, newer.ID, older.ID},
		[]int64{refreshed.Posts[0].ID, refreshed.Posts[1].ID, refreshed.Posts[2].ID})
	require.Nil(t, refreshed.NextCursor)

	outsideFeed, err := client.NewFeedClient(outsider.api).ListFeed(0, "")
	require.NoError(t, err)
	require.NotNil(t, outsideFeed.Posts)
	require.Empty(t, outsideFeed.Posts)
	require.Nil(t, outsideFeed.NextCursor)
}
