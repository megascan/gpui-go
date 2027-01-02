//go:build !race

package gpui

import "time"

const raceDetectorEnabled = false

func securityFV1Budget() time.Duration { return time.Second }
