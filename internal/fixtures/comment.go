package fixtures

import "time"

type CommentContent struct {
	Content string `json:"content"`
}

type Comment struct {
	ID        int64     `json:"id"`
	PostID    int64     `json:"post_id"`
	AuthorID  int64     `json:"author_id"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CommentPage struct {
	Comments   []Comment `json:"comments"`
	NextCursor *string   `json:"next_cursor"`
}
