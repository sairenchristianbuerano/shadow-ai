package awsread

import "time"

// SetThrottleBackoff shortens the first wait before a throttled request is
// sent again, and returns the function that puts it back.
func SetThrottleBackoff(d time.Duration) (restore func()) {
	old := throttleBackoff
	throttleBackoff = d
	return func() { throttleBackoff = old }
}
