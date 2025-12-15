package components

import (
	"fmt"
	"time"
)

var pst *time.Location

func init() {
	var err error
	pst, err = time.LoadLocation("America/Los_Angeles")
	if err != nil {
		pst = time.UTC
	}
}

func formatTime(t time.Time) string {
	return t.In(pst).Format("3:04 PM")
}

func formatDateTime(t time.Time) string {
	return t.In(pst).Format("Jan 2, 2006 at 3:04 PM MST")
}

func formatEstimate(minutes int64) string {
	if minutes < 60 {
		return fmt.Sprintf("%d min", minutes)
	}
	return fmt.Sprintf("%d hour", minutes/60)
}
