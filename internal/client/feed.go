package client

import (
	"net/url"
	"strconv"

	"github.com/Soloda1/pinstack-system-tests/internal/fixtures"
)

type FeedClient struct {
	client *Client
}

func NewFeedClient(client *Client) *FeedClient {
	return &FeedClient{client: client}
}

// ListFeed requests the first page when cursor is empty and uses the API default when limit is zero.
func (fc *FeedClient) ListFeed(limit int, cursor string) (*fixtures.FeedResponse, error) {
	query := url.Values{}
	if limit != 0 {
		query.Set("limit", strconv.Itoa(limit))
	}
	if cursor != "" {
		query.Set("cursor", cursor)
	}

	var response fixtures.FeedResponse
	if err := fc.client.Get("/v1/feed", query, &response); err != nil {
		return nil, err
	}
	return &response, nil
}
