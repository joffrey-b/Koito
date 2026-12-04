package db

// DayListening is the listening done on one calendar day.
type DayListening struct {
	Date    string `json:"date"` // YYYY-MM-DD, in the timeframe's timezone
	Listens int64  `json:"listens"`
	Seconds int64  `json:"seconds"` // sum of the listened tracks' durations; 0 when unknown
}
