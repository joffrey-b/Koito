package db

// ListenedArtist is an artist with listens, under its main name.
type ListenedArtist struct {
	ID      int32
	Name    string
	Listens int64
}

// ListenedAlbum is an album with listens, under its main title, with the name of its main artist.
type ListenedAlbum struct {
	ID      int32
	Title   string
	Artist  string // "" when the album has no artist
	Listens int64
}

// ListenedTrack is a track with listens, under its main title, with its album and the names of
// its artists, main artist first.
type ListenedTrack struct {
	ID      int32
	Title   string
	AlbumID int32
	Album   string
	Artists []string
	Listens int64
}

// QuickRepeat is a listen of the same track as the listen just before it, a few seconds later:
// most likely one play logged twice.
type QuickRepeat struct {
	TrackID    int32    `json:"track_id"`
	Title      string   `json:"title"`
	Artists    []string `json:"artists"`
	ListenedAt int64    `json:"listened_at"` // Unix time of the repeat
	Gap        int64    `json:"gap"`         // seconds after the listen before it
}
