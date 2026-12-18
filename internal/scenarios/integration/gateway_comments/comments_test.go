package gateway_comments

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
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

func TestCommentAuthorizationAndOwnership(t *testing.T) {
	author, reader := registerAccount(t), registerAccount(t)
	postID, otherPostID := publish(t, author), publish(t, author)
	guest := client.NewClient(cfg, log)
	guestComments := client.NewCommentClient(guest)
	readerComments := client.NewCommentClient(reader.api)
	path := fmt.Sprintf("/v1/posts/%d/comments", postID)
	payload := fixtures.CommentContent{Content: "Комментарий читателя"}

	empty := request(t, guest, http.MethodGet, path, nil, http.StatusOK)
	require.JSONEq(t, `{"comments":[],"next_cursor":null}`, string(empty))
	request(t, guest, http.MethodPost, path, payload, http.StatusUnauthorized)
	guest.SetToken("invalid-token")
	request(t, guest, http.MethodPost, path, payload, http.StatusUnauthorized)
	guest.SetToken("")

	spoof := map[string]any{"content": payload.Content, "author_id": author.id}
	request(t, reader.api, http.MethodPost, path, spoof, http.StatusBadRequest)
	created, err := readerComments.CreateComment(postID, payload.Content)
	require.NoError(t, err)
	require.Equal(t, reader.id, created.AuthorID)
	require.Equal(t, postID, created.PostID)

	item := fmt.Sprintf("%s/%d", path, created.ID)
	otherItem := fmt.Sprintf("/v1/posts/%d/comments/%d", otherPostID, created.ID)
	request(t, guest, http.MethodPut, item, payload, http.StatusUnauthorized)
	request(t, guest, http.MethodDelete, item, nil, http.StatusUnauthorized)
	request(t, author.api, http.MethodPut, item, payload, http.StatusForbidden)
	request(t, author.api, http.MethodDelete, item, nil, http.StatusForbidden)
	request(t, reader.api, http.MethodPut, otherItem, payload, http.StatusNotFound)
	request(t, reader.api, http.MethodDelete, otherItem, nil, http.StatusNotFound)

	before, err := guestComments.ListComments(postID, 0, "")
	require.NoError(t, err)
	require.Equal(t, []fixtures.Comment{*created}, before.Comments)
	edited, err := readerComments.UpdateComment(postID, created.ID, "  Исправленный текст  ")
	require.NoError(t, err)
	require.Equal(t, "Исправленный текст", edited.Content)
	require.Equal(t, created.ID, edited.ID)
	require.Equal(t, created.CreatedAt, edited.CreatedAt)
	require.True(t, edited.UpdatedAt.After(created.UpdatedAt))

	request(t, reader.api, http.MethodDelete, item, nil, http.StatusNoContent)
	request(t, reader.api, http.MethodDelete, item, nil, http.StatusNotFound)
	empty = request(t, guest, http.MethodGet, path, nil, http.StatusOK)
	require.JSONEq(t, `{"comments":[],"next_cursor":null}`, string(empty))
}

func TestCommentPaginationAndTextLimits(t *testing.T) {
	author := registerAccount(t)
	postID, otherPostID := publish(t, author), publish(t, author)
	comments := client.NewCommentClient(author.api)
	guest := client.NewClient(cfg, log)
	public := client.NewCommentClient(guest)
	path := fmt.Sprintf("/v1/posts/%d/comments", postID)
	otherPath := fmt.Sprintf("/v1/posts/%d/comments", otherPostID)

	for _, text := range []string{" \t\u2003 ", "null\x00byte", strings.Repeat("ж", 2001)} {
		request(t, author.api, http.MethodPost, path, fixtures.CommentContent{Content: text}, http.StatusBadRequest)
	}
	request(t, author.api, http.MethodPost, path, fixtures.CommentContent{Content: strings.Repeat("x", 32*1024)}, http.StatusRequestEntityTooLarge)

	maxText := strings.Repeat("я", 2000)
	older, err := comments.CreateComment(postID, maxText)
	require.NoError(t, err)
	require.Equal(t, maxText, older.Content)
	newer, err := comments.CreateComment(postID, "Новый комментарий")
	require.NoError(t, err)
	_, err = comments.CreateComment(otherPostID, "Комментарий другой публикации")
	require.NoError(t, err)

	first, err := public.ListComments(postID, 1, "")
	require.NoError(t, err)
	require.Equal(t, []fixtures.Comment{*newer}, first.Comments)
	require.NotNil(t, first.NextCursor)
	require.NotEmpty(t, *first.NextCursor)
	cursor := *first.NextCursor

	inserted, err := comments.CreateComment(postID, "Создан между страницами")
	require.NoError(t, err)
	require.NoError(t, comments.DeleteComment(postID, newer.ID))
	last, err := public.ListComments(postID, 1, cursor)
	require.NoError(t, err)
	require.Equal(t, []fixtures.Comment{*older}, last.Comments)
	require.Nil(t, last.NextCursor)
	refreshed, err := public.ListComments(postID, 0, "")
	require.NoError(t, err)
	require.Equal(t, []fixtures.Comment{*inserted, *older}, refreshed.Comments)
	require.Nil(t, refreshed.NextCursor)

	query := url.Values{"limit": {"1"}, "cursor": {cursor}}
	request(t, guest, http.MethodGet, otherPath+"?"+query.Encode(), nil, http.StatusBadRequest)
	for _, query := range []string{"limit=0", "limit=101", "limit=1&limit=2", "cursor=bad", "cursor="} {
		request(t, guest, http.MethodGet, path+"?"+query, nil, http.StatusBadRequest)
	}
}
