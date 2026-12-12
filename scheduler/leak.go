package scheduler

import (
	"os"
	"sync"
	"testing"
	"weak"
)

const defaultFallbackLeakSinkLimit = 256

// LeakSink collects strict leak reports and GC cleanup diagnostic violations for a single
// App or TestScheduler scope.
type LeakSink struct {
	mu         sync.Mutex
	reports    []string
	maxReports int
}

// NewLeakSink returns an unbounded scoped LeakSink.
func NewLeakSink() *LeakSink {
	return &LeakSink{}
}

// NewBoundedLeakSink returns a LeakSink that retains at most limit reports, dropping the oldest
// entries when full so standalone fallback sinks cannot grow without bound.
func NewBoundedLeakSink(limit int) *LeakSink {
	if limit < 1 {
		limit = 1
	}
	return &LeakSink{maxReports: limit}
}

// Record appends report to the sink.
func (s *LeakSink) Record(report string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.maxReports > 0 && len(s.reports) >= s.maxReports {
		copy(s.reports, s.reports[1:])
		s.reports[len(s.reports)-1] = report
	} else {
		s.reports = append(s.reports, report)
	}
	s.mu.Unlock()
}

// Take returns all recorded reports and clears the sink.
func (s *LeakSink) Take() []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	reports := s.reports
	s.reports = nil
	s.mu.Unlock()
	return reports
}

var fallbackLeakSink = NewBoundedLeakSink(defaultFallbackLeakSinkLimit)

// RecordStrictLeak records report into sink when it is still live, or into the bounded
// process-level fallback sink for standalone handles created without an App or TestScheduler.
func RecordStrictLeak(sink weak.Pointer[LeakSink], report string) {
	if s := sink.Value(); s != nil {
		s.Record(report)
		return
	}
	fallbackLeakSink.Record(report)
}

// TakeFallbackLeakReports returns and clears reports recorded in the bounded fallback sink.
func TakeFallbackLeakReports() []string {
	return fallbackLeakSink.Take()
}

var strictLeakDetection = sync.OnceValue(func() bool {
	value, set := os.LookupEnv("GPUI_LEAK_DETECTION")
	return parseStrictLeakDetection(value, set, testing.Testing())
})

func parseStrictLeakDetection(value string, set, inTest bool) bool {
	return value == "strict" || (inTest && !set)
}

// StrictLeakDetection reports whether GPUI_LEAK_DETECTION=strict is active (default in tests
// when GPUI_LEAK_DETECTION is unset).
func StrictLeakDetection() bool {
	return strictLeakDetection()
}
