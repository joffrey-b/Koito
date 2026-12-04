package db

// MissingImageItem is an album or artist that has no image, with how often it was played.
type MissingImageItem struct {
	ID          int32    `json:"id"`
	Name        string   `json:"name"`
	Artists     []string `json:"artists,omitempty"` // albums only
	ListenCount int64    `json:"listen_count"`
}
