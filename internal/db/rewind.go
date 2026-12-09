package db

// DayListening is the listening done on one calendar day.
type DayListening struct {
	Date    string `json:"date"` // YYYY-MM-DD, in the timeframe's timezone
	Listens int64  `json:"listens"`
	Seconds int64  `json:"seconds"` // sum of the listened tracks' durations; 0 when unknown
}

// TimedListen is one listen, with the length of its track.
type TimedListen struct {
	ListenedAt int64 // Unix time
	TrackID    int32
	Duration   int32 // the track's length in seconds; 0 when unknown
}

// ArtistReturn is when an artist played in a timeframe had last been played before it.
type ArtistReturn struct {
	ArtistID    int32
	Listens     int64 // in the timeframe
	FirstListen int64 // Unix time of the artist's first listen in the timeframe
	LastBefore  int64 // Unix time of the artist's last dated listen before the timeframe; 0 if none
}
