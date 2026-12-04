package db

// HabitBucket is the listening done in one hour of the day or on one day of the week.
type HabitBucket struct {
	Listens int64 `json:"listens"`
	Seconds int64 `json:"seconds"` // sum of the listened tracks' durations; 0 when unknown
}

// ListeningHabits splits listening by local hour of the day and day of the week.
type ListeningHabits struct {
	ByHour    [24]HabitBucket `json:"by_hour"`    // index 0 is 00:00 to 00:59
	ByWeekday [7]HabitBucket  `json:"by_weekday"` // index 0 is Sunday, like time.Weekday
}
