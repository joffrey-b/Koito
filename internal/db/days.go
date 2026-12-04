package db

import "time"

// StartOfDay returns the first instant of a calendar day in loc. Where daylight saving time starts
// at midnight (e.g. America/Santiago, America/Havana), midnight doesn't exist on that day and
// time.Date can return 23:00 of the day before, so the result is moved forward to the first
// instant that falls on the requested day. year, month and day are normalized like time.Date
// does, so day 32 of a month is the 1st of the next one.
func StartOfDay(year int, month time.Month, day int, loc *time.Location) time.Time {
	// Normalize the date in UTC, where every day starts at midnight.
	d := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	t := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
	// Offsets change by whole quarter hours, so stepping by 15 minutes lands exactly on the
	// first instant of the day. A transition never skips more than a couple of hours.
	for i := 0; i < 16 && (t.Year() != d.Year() || t.Month() != d.Month() || t.Day() != d.Day()); i++ {
		t = t.Add(15 * time.Minute)
	}
	return t
}
