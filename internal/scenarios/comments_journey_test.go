package scenarios

import (
	"slices"
	"testing"

	"github.com/Soloda1/pinstack-system-tests/internal/client"
	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
	"github.com/stretchr/testify/require"
)

func testPostComments(t *testing.T) {
	type account struct {
		id    int64
		token string
	}
	signIn := func() account {
		t.Helper()
		journey, _, _, teardown := setup(t)
		t.Cleanup(teardown)
		apiClient.SetToken("")
		credentials := fixtures.GenerateLoginRequest(journey.RegisterRequest.Username, journey.RegisterRequest.Password)
		login, err := authClient.Login(*credentials)
		require.NoError(t, err)
		require.NotEmpty(t, login.AccessToken)
		user, err := userClient.GetUserByUsername(journey.RegisterRequest.Username)
		require.NoError(t, err)
		return account{id: user.ID, token: login.AccessToken}
	}
	author, reader := signIn(), signIn()
	comments := client.NewCommentClient(apiClient)

	apiClient.SetToken(author.token)
	post, err := postClient.CreatePost(*fixtures.GenerateCreatePostRequest())
	require.NoError(t, err)
	createdPosts = append(createdPosts, PostCleanupInfo{ID: post.ID, AccessToken: author.token})

	apiClient.SetToken(reader.token)
	_, err = relationClient.Follow(author.id)
	require.NoError(t, err)
	if cfg.Test.Cleanup {
		t.Cleanup(func() {
			apiClient.SetToken(reader.token)
			_, err := relationClient.Unfollow(author.id)
			if err != nil {
				t.Errorf("clean up following %d: %v", author.id, err)
			}
		})
	}

	page, err := client.NewFeedClient(apiClient).ListFeed(0, "")
	require.NoError(t, err)
	require.Len(t, page.Posts, 1)
	require.Equal(t, post.ID, page.Posts[0].ID)
	openedPost := page.Posts[0].ID
	fromReader, err := comments.CreateComment(openedPost, "Комментарий читателя")
	require.NoError(t, err)
	require.Equal(t, reader.id, fromReader.AuthorID)

	apiClient.SetToken(author.token)
	fromAuthor, err := comments.CreateComment(openedPost, "Ответ автора публикации")
	require.NoError(t, err)
	require.Equal(t, author.id, fromAuthor.AuthorID)
	_, err = comments.UpdateComment(openedPost, fromReader.ID, "Чужая правка")
	require.EqualError(t, err, "forbidden")
	require.EqualError(t, comments.DeleteComment(openedPost, fromReader.ID), "forbidden")

	apiClient.SetToken("")
	public, err := comments.ListComments(openedPost, 0, "")
	require.NoError(t, err)
	require.Equal(t, []fixtures.Comment{*fromAuthor, *fromReader}, public.Comments)
	_, err = comments.CreateComment(openedPost, "Комментарий гостя")
	require.EqualError(t, err, "unauthenticated")

	apiClient.SetToken(reader.token)
	edited, err := comments.UpdateComment(openedPost, fromReader.ID, "Исправленный комментарий")
	require.NoError(t, err)
	require.Equal(t, fromReader.ID, edited.ID)
	require.Equal(t, fromReader.AuthorID, edited.AuthorID)
	require.Equal(t, "Исправленный комментарий", edited.Content)
	require.True(t, edited.CreatedAt.Equal(fromReader.CreatedAt))
	require.False(t, edited.UpdatedAt.Before(fromReader.UpdatedAt))

	apiClient.SetToken("")
	public, err = comments.ListComments(openedPost, 0, "")
	require.NoError(t, err)
	require.Equal(t, []fixtures.Comment{*fromAuthor, *edited}, public.Comments)

	apiClient.SetToken(reader.token)
	require.NoError(t, comments.DeleteComment(openedPost, edited.ID))
	apiClient.SetToken(author.token)
	remaining, err := comments.ListComments(openedPost, 0, "")
	require.NoError(t, err)
	require.Equal(t, []fixtures.Comment{*fromAuthor}, remaining.Comments)
	require.NoError(t, postClient.DeletePost(openedPost))
	createdPosts = slices.DeleteFunc(createdPosts, func(post PostCleanupInfo) bool { return post.ID == openedPost })

	apiClient.SetToken("")
	_, err = comments.ListComments(openedPost, 0, "")
	require.EqualError(t, err, "post or comment not found")
}
