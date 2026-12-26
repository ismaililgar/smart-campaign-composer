// Package calendar knows which day it is in Türkiye. It is pure: the instant is
// always passed in.
package calendar

import "time"

// Date is a calendar day. Being free of a clock and a time zone, it pins down
// what is computed from it completely.
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// Today returns the calendar day in Türkiye at the given instant.
func Today(now time.Time) Date {
	year, month, day := now.In(turkey).Date()
	return Date{Year: year, Month: month, Day: day}
}

// AddDays returns the day n days after d, or before it if n is negative.
func (d Date) AddDays(n int) Date {
	return Today(d.Start().AddDate(0, 0, n))
}

// Start returns the first instant of the day in Türkiye.
func (d Date) Start() time.Time {
	return time.Date(d.Year, d.Month, d.Day, 0, 0, 0, 0, turkey)
}

// turkey is a fixed offset (no daylight saving since 2016), so no time zone
// database is involved.
var turkey = time.FixedZone("Europe/Istanbul", 3*60*60)
