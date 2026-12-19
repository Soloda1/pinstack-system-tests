package client

import (
	"fmt"

	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
)

type LikeClient struct {
	client *Client
}

func NewLikeClient(client *Client) *LikeClient {
	return &LikeClient{client: client}
}

func (lc *LikeClient) SetPostLike(postID int64) error {
	return lc.client.Put(ownPostLikePath(postID), nil, nil)
}

func (lc *LikeClient) RemovePostLike(postID int64) error {
	return lc.client.Delete(ownPostLikePath(postID), nil)
}

func (lc *LikeClient) GetPostLike(postID int64) (*fixtures.PostLikeSummary, error) {
	var summary fixtures.PostLikeSummary
	if err := lc.client.Get(ownPostLikePath(postID), nil, &summary); err != nil {
		return nil, err
	}
	return &summary, nil
}

func ownPostLikePath(postID int64) string {
	return fmt.Sprintf("/v1/posts/%d/likes/me", postID)
}
