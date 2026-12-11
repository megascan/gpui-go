//go:build race

package gpui

import "time"

const raceDetectorEnabled = true

func securityFV1Budget() time.Duration { return 10 * time.Second }
