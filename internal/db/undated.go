package db

// UndatedListenCutoff is the Unix time (1970-01-02 00:00 UTC) before which a listen is treated as
// undated. Some imports, such as old iTunes plays exported by Last.fm, store listens that have no
// date as 1970-01-01. Those listens still count in totals, but are left out of statistics about
// when listening happened, such as days active and average daily plays.
const UndatedListenCutoff int64 = 86400
