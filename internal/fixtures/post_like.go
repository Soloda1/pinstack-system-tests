package fixtures

type PostLikeSummary struct {
	LikesCount int64 `json:"likes_count"`
	LikedByMe  bool  `json:"liked_by_me"`
}
