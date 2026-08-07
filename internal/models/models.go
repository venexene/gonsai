package models

type Comment struct {
	ID        int64     `json:"id"`
	ParentID  *int64    `json:"parent_id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt string    `json:"created_at"`
	UpdatedAt string    `json:"updated_at"`
	Level     int       `json:"level,omitempty"`
	Snippet   string    `json:"snippet,omitempty"`
	Parents   []Comment `json:"parents,omitempty"`
}
