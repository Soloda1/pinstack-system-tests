package client

import (
	"fmt"
	"net/url"
	"strconv"

	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
)

type CommentClient struct {
	client *Client
}

func NewCommentClient(client *Client) *CommentClient {
	return &CommentClient{client: client}
}

func (cc *CommentClient) CreateComment(postID int64, content string) (*fixtures.Comment, error) {
	var comment fixtures.Comment
	body := fixtures.CommentContent{Content: content}
	if err := cc.client.Post(commentsPath(postID), body, &comment); err != nil {
		return nil, err
	}
	return &comment, nil
}

// ListComments requests the first page when cursor is empty and the default size when limit is zero.
func (cc *CommentClient) ListComments(postID int64, limit int, cursor string) (*fixtures.CommentPage, error) {
	query := url.Values{}
	if limit != 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	var page fixtures.CommentPage
	if err := cc.client.Get(commentsPath(postID), query, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

func (cc *CommentClient) UpdateComment(postID, commentID int64, content string) (*fixtures.Comment, error) {
	var comment fixtures.Comment
	body := fixtures.CommentContent{Content: content}
	if err := cc.client.Put(commentPath(postID, commentID), body, &comment); err != nil {
		return nil, err
	}
	return &comment, nil
}

func (cc *CommentClient) DeleteComment(postID, commentID int64) error {
	return cc.client.Delete(commentPath(postID, commentID), nil)
}

func commentsPath(postID int64) string {
	return fmt.Sprintf("/v1/posts/%d/comments", postID)
}

func commentPath(postID, commentID int64) string {
	return commentsPath(postID) + "/" + strconv.FormatInt(commentID, 10)
}
