package gateway_likes

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"testing"
	"time"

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

type account struct {
	api *client.Client
	id  int64
}

func registerAccount(t *testing.T) account {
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
	return account{api: api, id: user.ID}
}

func publish(t *testing.T, author account) int64 {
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
	return post.ID
}

func follow(t *testing.T, reader, author account) {
	t.Helper()
	relations := client.NewRelationClient(reader.api)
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

func request(t *testing.T, api *client.Client, method, path string, body any, status int) json.RawMessage {
	t.Helper()
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		require.NoError(t, err)
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(t.Context(), method, api.BaseURL+path, payload)
	require.NoError(t, err)
	if token := api.GetToken(); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := api.HTTPClient.Do(req)
	require.NoError(t, err)
	defer res.Body.Close()
	response, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, status, res.StatusCode, "%s %s: %s", method, req.URL.Path, response)

	if status == http.StatusNoContent {
		require.Empty(t, response)
		return nil
	}
	var envelope struct {
		Status  int             `json:"status"`
		Data    json.RawMessage `json:"data"`
		Message string          `json:"message"`
	}
	require.NoError(t, json.Unmarshal(response, &envelope))
	require.Equal(t, status, envelope.Status)
	if status >= 400 {
		require.NotEmpty(t, envelope.Message)
		require.Empty(t, envelope.Data)
	} else {
		require.NotEmpty(t, envelope.Data)
	}
	return envelope.Data
}

func TestPostLikesAuthorizationAndIdempotency(t *testing.T) {
	author, reader := registerAccount(t), registerAccount(t)
	postID := publish(t, author)
	guest := client.NewClient(cfg, log)
	readerLikes := client.NewLikeClient(reader.api)
	authorLikes := client.NewLikeClient(author.api)
	publicPosts := client.NewPostClient(guest)
	path := fmt.Sprintf("/v1/posts/%d/likes/me", postID)

	for _, method := range []string{http.MethodGet, http.MethodPut, http.MethodDelete} {
		request(t, guest, method, path, nil, http.StatusUnauthorized)
		guest.SetToken("invalid-token")
		request(t, guest, method, path, nil, http.StatusUnauthorized)
		guest.SetToken("")
		request(t, reader.api, method, "/v1/posts/0/likes/me", nil, http.StatusBadRequest)
		missing := fmt.Sprintf("/v1/posts/%d/likes/me", int64(math.MaxInt64))
		request(t, reader.api, method, missing, nil, http.StatusNotFound)
	}
	empty := request(t, reader.api, http.MethodGet, path, nil, http.StatusOK)
	require.JSONEq(t, `{"likes_count":0,"liked_by_me":false}`, string(empty))
	post, err := publicPosts.GetPostByID(postID)
	require.NoError(t, err)
	require.NotNil(t, post.LikesCount)
	require.Zero(t, *post.LikesCount)
	require.Nil(t, post.LikedByMe)
	request(t, reader.api, http.MethodDelete, path, nil, http.StatusNoContent)

	const count = 6
	ready := make(chan struct{})
	results := make(chan error, count)
	for range count {
		go func() {
			<-ready
			results <- readerLikes.SetPostLike(postID)
		}()
	}
	close(ready)
	for range count {
		if err := <-results; err != nil {
			t.Errorf("parallel PUT failed: %v", err)
		}
	}
	forged := fmt.Sprintf("%s?user_id=%d", path, author.id)
	request(t, reader.api, http.MethodPut, forged, map[string]int64{"user_id": author.id}, http.StatusNoContent)
	checkState(t, readerLikes, postID, 1, true)
	checkState(t, authorLikes, postID, 1, false)

	post, err = publicPosts.GetPostByID(postID)
	require.NoError(t, err)
	require.NotNil(t, post.LikesCount)
	require.EqualValues(t, 1, *post.LikesCount)
	require.Nil(t, post.LikedByMe)

	require.NoError(t, authorLikes.SetPostLike(postID))
	checkState(t, authorLikes, postID, 2, true)
	for range 2 {
		request(t, reader.api, http.MethodDelete, forged, nil, http.StatusNoContent)
	}
	checkState(t, readerLikes, postID, 1, false)
	checkState(t, authorLikes, postID, 1, true)
}

func TestPostLikesPublicListAndFeedPages(t *testing.T) {
	author, firstReader, secondReader := registerAccount(t), registerAccount(t), registerAccount(t)
	older, newer := publish(t, author), publish(t, author)
	follow(t, firstReader, author)
	follow(t, secondReader, author)

	firstLikes := client.NewLikeClient(firstReader.api)
	secondLikes := client.NewLikeClient(secondReader.api)
	require.NoError(t, firstLikes.SetPostLike(older))
	require.NoError(t, secondLikes.SetPostLike(newer))

	guest := client.NewClient(cfg, log)
	listed, err := client.NewPostClient(guest).ListPosts(author.id, time.Time{}, time.Time{}, 0, 2)
	require.NoError(t, err)
	require.Len(t, listed.Posts, 2)
	require.Equal(t, []int64{newer, older}, []int64{listed.Posts[0].ID, listed.Posts[1].ID})
	for _, item := range listed.Posts {
		require.NotNil(t, item.LikesCount)
		require.EqualValues(t, 1, *item.LikesCount)
		require.Nil(t, item.LikedByMe)
	}

	firstFeed := client.NewFeedClient(firstReader.api)
	secondFeed := client.NewFeedClient(secondReader.api)
	first, err := firstFeed.ListFeed(1, "")
	require.NoError(t, err)
	require.Len(t, first.Posts, 1)
	checkFeedItem(t, first.Posts[0], newer, 1, false)
	require.NotNil(t, first.NextCursor)
	second, err := secondFeed.ListFeed(1, "")
	require.NoError(t, err)
	require.Len(t, second.Posts, 1)
	checkFeedItem(t, second.Posts[0], newer, 1, true)
	require.NotNil(t, second.NextCursor)

	inserted := publish(t, author)
	require.NoError(t, secondLikes.RemovePostLike(newer))
	firstLast, err := firstFeed.ListFeed(1, *first.NextCursor)
	require.NoError(t, err)
	require.Len(t, firstLast.Posts, 1)
	checkFeedItem(t, firstLast.Posts[0], older, 1, true)
	require.Nil(t, firstLast.NextCursor)
	secondLast, err := secondFeed.ListFeed(1, *second.NextCursor)
	require.NoError(t, err)
	require.Len(t, secondLast.Posts, 1)
	checkFeedItem(t, secondLast.Posts[0], older, 1, false)
	require.Nil(t, secondLast.NextCursor)

	refreshed, err := secondFeed.ListFeed(0, "")
	require.NoError(t, err)
	require.Len(t, refreshed.Posts, 3)
	checkFeedItem(t, refreshed.Posts[0], inserted, 0, false)
	checkFeedItem(t, refreshed.Posts[1], newer, 0, false)
	checkFeedItem(t, refreshed.Posts[2], older, 1, false)
}

func checkState(t *testing.T, likes *client.LikeClient, postID, count int64, liked bool) {
	t.Helper()
	summary, err := likes.GetPostLike(postID)
	require.NoError(t, err)
	require.Equal(t, fixtures.PostLikeSummary{LikesCount: count, LikedByMe: liked}, *summary)
}

func checkFeedItem(t *testing.T, post fixtures.Post, postID, count int64, liked bool) {
	t.Helper()
	require.Equal(t, postID, post.ID)
	require.NotNil(t, post.LikesCount)
	require.Equal(t, count, *post.LikesCount)
	require.NotNil(t, post.LikedByMe)
	require.Equal(t, liked, *post.LikedByMe)
}
