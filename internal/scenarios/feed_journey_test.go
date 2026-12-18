package scenarios

import (
	"slices"
	"testing"

	"github.com/Soloda1/pinstack-system-tests/internal/client"
	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
	"github.com/stretchr/testify/require"
)

func testSubscriptionFeed(t *testing.T) {
	type account struct {
		journey *fixtures.UserJourney
		id      int64
		token   string
	}
	newAccount := func() account {
		journey, token, _, teardown := setup(t)
		t.Cleanup(teardown)
		user, err := userClient.GetUserByUsername(journey.RegisterRequest.Username)
		require.NoError(t, err)
		return account{journey: journey, id: user.ID, token: token}
	}

	reader, firstAuthor, secondAuthor, outsider := newAccount(), newAccount(), newAccount(), newAccount()
	credentials := fixtures.GenerateLoginRequest(reader.journey.RegisterRequest.Username, reader.journey.RegisterRequest.Password)
	login, err := authClient.Login(*credentials)
	require.NoError(t, err)
	require.NotEmpty(t, login.AccessToken)
	reader.token = login.AccessToken

	feed := client.NewFeedClient(apiClient)
	read := func(limit int, cursor string) *fixtures.FeedResponse {
		t.Helper()
		apiClient.SetToken(reader.token)
		page, err := feed.ListFeed(limit, cursor)
		require.NoError(t, err)
		return page
	}
	publish := func(author account) int64 {
		t.Helper()
		apiClient.SetToken(author.token)
		post, err := postClient.CreatePost(*fixtures.GenerateCreatePostRequest())
		require.NoError(t, err)
		createdPosts = append(createdPosts, PostCleanupInfo{ID: post.ID, AccessToken: author.token})
		return post.ID
	}

	older := publish(firstAuthor)
	newer := publish(secondAuthor)
	publish(outsider)
	publish(reader)
	initial := read(0, "")
	require.Empty(t, initial.Posts)
	require.Nil(t, initial.NextCursor)

	activeFollows := make(map[int64]bool)
	if cfg.Test.Cleanup {
		t.Cleanup(func() {
			apiClient.SetToken(reader.token)
			for id := range activeFollows {
				if _, err := relationClient.Unfollow(id); err != nil {
					t.Errorf("clean up following %d: %v", id, err)
				}
			}
		})
	}
	for _, author := range []account{firstAuthor, secondAuthor} {
		apiClient.SetToken(reader.token)
		_, err := relationClient.Follow(author.id)
		require.NoError(t, err)
		activeFollows[author.id] = true
	}

	first := read(1, "")
	require.Len(t, first.Posts, 1)
	require.Equal(t, newer, first.Posts[0].ID)
	require.NotNil(t, first.NextCursor)
	last := read(1, *first.NextCursor)
	require.Len(t, last.Posts, 1)
	require.Equal(t, older, last.Posts[0].ID)
	require.Nil(t, last.NextCursor)

	_, err = relationClient.Unfollow(secondAuthor.id)
	require.NoError(t, err)
	delete(activeFollows, secondAuthor.id)
	remaining := read(0, "")
	require.Len(t, remaining.Posts, 1)
	require.Equal(t, older, remaining.Posts[0].ID)

	apiClient.SetToken(firstAuthor.token)
	require.NoError(t, postClient.DeletePost(older))
	createdPosts = slices.DeleteFunc(createdPosts, func(post PostCleanupInfo) bool { return post.ID == older })
	deleted := read(0, "")
	require.Empty(t, deleted.Posts)
	require.Nil(t, deleted.NextCursor)
}
