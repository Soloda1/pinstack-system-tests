package scenarios

import (
	"slices"
	"testing"

	"github.com/Soloda1/pinstack-system-tests/internal/client"
	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
	"github.com/stretchr/testify/require"
)

func testPostLikes(t *testing.T) {
	type account struct {
		id    int64
		token string
	}
	newAccount := func() account {
		t.Helper()
		journey, token, _, teardown := setup(t)
		t.Cleanup(teardown)
		user, err := userClient.GetUserByUsername(journey.RegisterRequest.Username)
		require.NoError(t, err)
		return account{id: user.ID, token: token}
	}
	author, firstReader, secondReader := newAccount(), newAccount(), newAccount()
	likes := client.NewLikeClient(apiClient)
	feed := client.NewFeedClient(apiClient)

	apiClient.SetToken(author.token)
	post, err := postClient.CreatePost(*fixtures.GenerateCreatePostRequest())
	require.NoError(t, err)
	createdPosts = append(createdPosts, PostCleanupInfo{ID: post.ID, AccessToken: author.token})

	for _, reader := range []account{firstReader, secondReader} {
		apiClient.SetToken(reader.token)
		_, err := relationClient.Follow(author.id)
		require.NoError(t, err)
		if cfg.Test.Cleanup {
			t.Cleanup(func() {
				apiClient.SetToken(reader.token)
				if _, err := relationClient.Unfollow(author.id); err != nil {
					t.Errorf("clean up following %d: %v", author.id, err)
				}
			})
		}
	}

	apiClient.SetToken("")
	public, err := postClient.GetPostByID(post.ID)
	require.NoError(t, err)
	require.NotNil(t, public.LikesCount)
	require.Zero(t, *public.LikesCount)
	require.Nil(t, public.LikedByMe)

	apiClient.SetToken(firstReader.token)
	page, err := feed.ListFeed(0, "")
	require.NoError(t, err)
	require.Len(t, page.Posts, 1)
	require.Equal(t, post.ID, page.Posts[0].ID)
	openedPost := page.Posts[0].ID
	require.NoError(t, likes.SetPostLike(openedPost))
	require.NoError(t, likes.SetPostLike(openedPost))

	checkView := func(reader account, count int64, expected bool) {
		t.Helper()
		apiClient.SetToken(reader.token)
		summary, err := likes.GetPostLike(openedPost)
		require.NoError(t, err)
		require.Equal(t, fixtures.PostLikeSummary{LikesCount: count, LikedByMe: expected}, *summary)
		page, err := feed.ListFeed(0, "")
		require.NoError(t, err)
		require.Len(t, page.Posts, 1)
		item := page.Posts[0]
		require.Equal(t, openedPost, item.ID)
		require.NotNil(t, item.LikesCount)
		require.Equal(t, count, *item.LikesCount)
		require.NotNil(t, item.LikedByMe)
		require.Equal(t, expected, *item.LikedByMe)
	}
	checkView(firstReader, 1, true)
	checkView(secondReader, 1, false)

	apiClient.SetToken("")
	public, err = postClient.GetPostByID(openedPost)
	require.NoError(t, err)
	require.NotNil(t, public.LikesCount)
	require.EqualValues(t, 1, *public.LikesCount)
	require.Nil(t, public.LikedByMe)

	apiClient.SetToken(secondReader.token)
	require.NoError(t, likes.SetPostLike(openedPost))
	apiClient.SetToken(firstReader.token)
	require.NoError(t, likes.RemovePostLike(openedPost))
	require.NoError(t, likes.RemovePostLike(openedPost))
	checkView(firstReader, 1, false)
	checkView(secondReader, 1, true)

	apiClient.SetToken(author.token)
	require.NoError(t, postClient.DeletePost(openedPost))
	createdPosts = slices.DeleteFunc(createdPosts, func(post PostCleanupInfo) bool { return post.ID == openedPost })
	apiClient.SetToken(secondReader.token)
	_, err = likes.GetPostLike(openedPost)
	require.EqualError(t, err, "post not found")
	require.EqualError(t, likes.SetPostLike(openedPost), "post not found")
	require.EqualError(t, likes.RemovePostLike(openedPost), "post not found")
	page, err = feed.ListFeed(0, "")
	require.NoError(t, err)
	require.Empty(t, page.Posts)
	require.Nil(t, page.NextCursor)
}
