package gateway_posts

import (
	"fmt"
	"github.com/soloda1/pinstack-proto-definitions/custom_errors"
	"testing"
	"time"

	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupCreatePostTest(t *testing.T, tc *TestContext) (string, int64, func()) {
	t.Helper()

	registerReq := fixtures.GenerateRegisterRequest()
	log.Info("Setting up create post test", "test", t.Name(), "username", registerReq.Username)

	tokens, err := tc.AuthClient.Register(*registerReq)
	require.NoError(t, err, "Failed to register test user")

	userByUsername, err := tc.UserClient.GetUserByUsername(registerReq.Username)
	require.NoError(t, err, "Failed to get user info for post creation test")

	tc.TrackUserForCleanup(userByUsername.ID, userByUsername.Username, tokens.AccessToken)

	return tokens.AccessToken, userByUsername.ID, func() {
		log.Info("Create post test complete, local cleanup", "test", t.Name())
		tc.APIClient.SetToken("")
	}
}

func TestCreatePostSuccess(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	accessToken, userID, teardown := setupCreatePostTest(t, tc)
	defer teardown()

	tc.APIClient.SetToken(accessToken)

	postReq := fixtures.GenerateCreatePostRequest()

	createdPost, err := tc.PostClient.CreatePost(*postReq)
	require.NoError(t, err)

	tc.TrackPostForCleanup(createdPost.ID, userID, accessToken)

	assert.NotEqual(t, 0, createdPost.ID, "Post ID should not be zero")
	assert.Equal(t, postReq.Title, createdPost.Title, "Post title should match the request")
	assert.Equal(t, postReq.Content, createdPost.Content, "Post content should match the request")
	assert.Equal(t, userID, createdPost.AuthorID, "Author ID should match the authenticated user")

	assert.Equal(t, len(postReq.MediaItems), len(createdPost.Media), "Number of media items should match")
	if len(postReq.MediaItems) > 0 {
		mediaMap := make(map[string]bool)
		for _, item := range createdPost.Media {
			mediaMap[item.URL] = true
		}
		for _, requestItem := range postReq.MediaItems {
			assert.True(t, mediaMap[requestItem.URL], "Media URL should be present in response")
		}
	}

	assert.Equal(t, len(postReq.Tags), len(createdPost.Tags), "Number of tags should match")
	if len(postReq.Tags) > 0 {
		tagMap := make(map[string]bool)
		for _, tag := range createdPost.Tags {
			tagMap[tag.Name] = true
		}
		for _, requestTag := range postReq.Tags {
			assert.True(t, tagMap[requestTag], "Tag name should be present in response")
		}
	}

	retrievedPost, err := tc.PostClient.GetPostByID(createdPost.ID)
	require.NoError(t, err)

	assert.Equal(t, createdPost.ID, retrievedPost.ID, "Retrieved post ID should match created post ID")
	assert.Equal(t, createdPost.Title, retrievedPost.Title, "Retrieved post title should match")
	assert.Equal(t, createdPost.Content, retrievedPost.Content, "Retrieved post content should match")
}

func TestCreatePostUnauthorized(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	_, _, teardown := setupCreatePostTest(t, tc)
	defer teardown()

	tc.APIClient.SetToken("")

	postReq := fixtures.GenerateCreatePostRequest()

	_, err := tc.PostClient.CreatePost(*postReq)
	require.Error(t, err)
	assert.Contains(t, err.Error(), custom_errors.ErrUnauthenticated.Error())

	tc.APIClient.SetToken("invalid_token")
	_, err = tc.PostClient.CreatePost(*postReq)
	require.Error(t, err)
	assert.Contains(t, err.Error(), custom_errors.ErrInvalidToken.Error())
}

func TestCreatePostValidationErrors(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	accessToken, _, teardown := setupCreatePostTest(t, tc)
	defer teardown()

	tc.APIClient.SetToken(accessToken)

	testCases := []struct {
		name        string
		postReq     fixtures.CreatePostRequest
		expectedErr string
	}{
		{
			name: "EmptyTitle",
			postReq: fixtures.CreatePostRequest{
				Title:   "",
				Content: "Test content",
			},
			expectedErr: custom_errors.ErrValidationFailed.Error(),
		},
		{
			name: "TitleTooLong",
			postReq: fixtures.CreatePostRequest{
				Title:   string(make([]byte, 256)), // Create a very long title
				Content: "Test content",
			},
			expectedErr: custom_errors.ErrValidationFailed.Error(),
		},
		{
			name: "InvalidMediaType",
			postReq: fixtures.CreatePostRequest{
				Title:   "Test Title",
				Content: "Test content",
				MediaItems: []fixtures.MediaItemInput{
					{
						Type: "invalid_type",
						URL:  "https://example.com/image.jpg",
					},
				},
			},
			expectedErr: custom_errors.ErrValidationFailed.Error(),
		},
		{
			name: "InvalidMediaURL",
			postReq: fixtures.CreatePostRequest{
				Title:   "Test Title",
				Content: "Test content",
				MediaItems: []fixtures.MediaItemInput{
					{
						Type: "image",
						URL:  "not-a-valid-url",
					},
				},
			},
			expectedErr: custom_errors.ErrValidationFailed.Error(),
		},
	}

	for _, tc := range testCases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := NewTestContext()
			defer ctx.Cleanup()

			accessToken, _, teardown := setupCreatePostTest(t, ctx)
			defer teardown()

			ctx.APIClient.SetToken(accessToken)

			_, err := ctx.PostClient.CreatePost(tc.postReq)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.expectedErr)
		})
	}
}

func TestCreateAndUpdatePostWithRepeatedTags(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	token, userID, teardown := setupCreatePostTest(t, tc)
	defer teardown()
	tc.APIClient.SetToken(token)

	prefix := fmt.Sprintf("repeated-%d", time.Now().UnixNano())
	common, initial, replacement := prefix+"-common", prefix+"-initial", prefix+"-replacement"
	request := fixtures.CreatePostRequest{
		Title:   "Repeated tags",
		Content: "One link per distinct tag.",
		Tags:    []string{common, initial, common, initial},
	}
	created, err := tc.PostClient.CreatePost(request)
	require.NoError(t, err)
	tc.TrackPostForCleanup(created.ID, userID, token)
	assert.ElementsMatch(t, []string{common, initial}, postTagNames(created.Tags))

	retrieved, err := tc.PostClient.GetPostByID(created.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{common, initial}, postTagNames(retrieved.Tags))

	_, err = tc.PostClient.UpdatePost(created.ID, fixtures.UpdatePostRequest{
		Tags: []string{common, replacement, replacement, common},
	})
	require.NoError(t, err)
	updated, err := tc.PostClient.GetPostByID(created.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{common, replacement}, postTagNames(updated.Tags))
}

func postTagNames(tags []fixtures.Tag) []string {
	names := make([]string, 0, len(tags))
	for _, tag := range tags {
		names = append(names, tag.Name)
	}
	return names
}

func TestCreatePostOrdersEqualMediaPositions(t *testing.T) {
	t.Parallel()
	tc := NewTestContext()
	defer tc.Cleanup()

	token, userID, teardown := setupCreatePostTest(t, tc)
	defer teardown()
	tc.APIClient.SetToken(token)

	request := fixtures.CreatePostRequest{
		Title:   "Attachment order",
		Content: "Attachments can share the same position.",
		MediaItems: []fixtures.MediaItemInput{
			{URL: "https://example.test/tied-first.png", Type: "image", Position: 4},
			{URL: "https://example.test/position-two.png", Type: "image", Position: 2},
			{URL: "https://example.test/tied-second.png", Type: "image", Position: 4},
		},
	}
	created, err := tc.PostClient.CreatePost(request)
	require.NoError(t, err)
	tc.TrackPostForCleanup(created.ID, userID, token)

	require.Len(t, created.Media, 3)
	assert.Equal(t, request.MediaItems[1].URL, created.Media[0].URL)
	assert.Equal(t, request.MediaItems[0].URL, created.Media[1].URL)
	assert.Equal(t, request.MediaItems[2].URL, created.Media[2].URL)
	assert.Less(t, created.Media[1].ID, created.Media[2].ID)

	retrieved, err := tc.PostClient.GetPostByID(created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.Media, retrieved.Media)

	listed, err := tc.PostClient.ListPosts(userID, time.Time{}, time.Time{}, 0, 10)
	require.NoError(t, err)
	require.Len(t, listed.Posts, 1)
	assert.Equal(t, created.ID, listed.Posts[0].ID)
	assert.Equal(t, created.Media, listed.Posts[0].Media)
}
