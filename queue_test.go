package gpui

import (
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/megascan/gpui-go/scheduler"
)

func TestQueue_BlockedReceiversEndWhenTheSenderDrops(t *testing.T) {
	sender, receiver := NewPriorityQueueReceiver[uint32]()
	done := make(chan []uint32, 2)
	var workers sync.WaitGroup
	for range 2 {
		receiver := receiver.Clone()
		workers.Go(func() {
			var received []uint32
			for item := range receiver.Iter() {
				received = append(received, item)
			}
			done <- received
		})
	}
	receiver.Close()

	if err := sender.Send(scheduler.PriorityMedium, 7); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("receivers keep waiting while the sender is alive")
	default:
	}

	sender.Close()
	var received []uint32
	for range 2 {
		select {
		case r := <-done:
			received = append(received, r...)
		case <-time.After(5 * time.Second):
			t.Fatal("a waiting receiver should end once the sender is dropped")
		}
	}
	if !slices.Equal(received, []uint32{7}) {
		t.Fatalf("received %v, want [7]", received)
	}
	workers.Wait()
}

func TestQueue_AllTasksGetYielded(t *testing.T) {
	tx, rx := NewPriorityQueueReceiver[int]()
	for _, s := range []struct {
		p Priority
		v int
	}{
		{scheduler.PriorityMedium, 20},
		{scheduler.PriorityHigh, 30},
		{scheduler.PriorityLow, 10},
		{scheduler.PriorityMedium, 21},
		{scheduler.PriorityHigh, 31},
	} {
		if err := tx.Send(s.p, s.v); err != nil {
			t.Fatal(err)
		}
	}

	tx.Close()

	got := slices.Sorted(rx.Iter())
	if want := []int{10, 20, 21, 30, 31}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestQueue_NewHighPrioTaskGetScheduledQuickly(t *testing.T) {
	tx, rx := NewPriorityQueueReceiver[int]()
	for range 100 {
		if err := tx.Send(scheduler.PriorityLow, 1); err != nil {
			t.Fatal(err)
		}
	}

	pop := func() int {
		v, err := rx.Pop()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := pop(); v != 1 {
		t.Fatalf("got %d, want 1", v)
	}
	if err := tx.Send(scheduler.PriorityHigh, 3); err != nil {
		t.Fatal(err)
	}
	if v := pop(); v != 3 {
		t.Fatalf("got %d, want 3", v)
	}
	if v := pop(); v != 1 {
		t.Fatalf("got %d, want 1", v)
	}
}

func TestQueue_SmallRngMatchesXoshiro256PlusPlus(t *testing.T) {
	rng := smallRng{s: [4]uint64{1, 2, 3, 4}}
	expected := []uint64{
		41943041,
		58720359,
		3588806011781223,
		3591011842654386,
		9228616714210784205,
		9973669472204895162,
		14011001112246962877,
		12406186145184390807,
		15849039046786891736,
		10450023813501588000,
	}
	for _, e := range expected {
		if got := rng.nextU64(); got != e {
			t.Fatalf("got %d, want %d", got, e)
		}
	}
}

func TestQueue_SmallRngSeedFromU64MatchesRand(t *testing.T) {
	rng := smallRngSeedFromU64(0)
	expected := []uint64{
		5987356902031041503,
		7051070477665621255,
		6633766593972829180,
		211316841551650330,
		9136120204379184874,
		379361710973160858,
		15813423377499357806,
		15596884590815070553,
		5439680534584881407,
		1369371744833522710,
	}
	for _, e := range expected {
		if got := rng.nextU64(); got != e {
			t.Fatalf("got %d, want %d", got, e)
		}
	}
}

func TestQueue_CloseIsIdempotentAndEndsReceivers(t *testing.T) {
	tx, rx := NewPriorityQueueReceiver[int]()
	tx.Close()
	tx.Close()
	if _, err := rx.Pop(); err == nil {
		t.Fatal("Pop after the last sender closed must fail")
	}
	rx.Close()
	rx.Close()
	tx2, rx2 := NewPriorityQueueReceiver[int]()
	rx2.Close()
	if err := tx2.Send(scheduler.PriorityLow, 1); err == nil {
		t.Fatal("Send without receivers must fail")
	}
}

func TestQueue_SteadyStateZeroAllocs(t *testing.T) {
	tx, rx := NewPriorityQueueReceiver[int]()
	defer tx.Close()
	defer rx.Close()

	for i := range 64 {
		if err := tx.Send(scheduler.PriorityMedium, i); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 64 {
		got, ok, err := rx.TryPop()
		if err != nil || !ok {
			t.Fatalf("TryPop[%d] failed: ok=%v err=%v", i, ok, err)
		}
		if got != i {
			t.Fatalf("TryPop[%d] = %d, want %d", i, got, i)
		}
	}

	i := 0
	allocs := testing.AllocsPerRun(1000, func() {
		if err := tx.Send(scheduler.PriorityMedium, i); err != nil {
			t.Fatal(err)
		}
		got, ok, err := rx.TryPop()
		if err != nil || !ok {
			t.Fatalf("TryPop failed: ok=%v err=%v", ok, err)
		}
		if got != i {
			t.Fatalf("got %d, want %d", got, i)
		}
		i++
	})
	if allocs != 0 {
		t.Fatalf("steady-state Send+TryPop allocated %.2f allocs/op, want 0", allocs)
	}
}

func TestQueue_BacklogFIFOAndZeroAllocs(t *testing.T) {
	tx, rx := NewPriorityQueueReceiver[int]()
	defer tx.Close()
	defer rx.Close()

	nextSend := 0
	nextPop := 0
	for range 5 {
		if err := tx.Send(scheduler.PriorityHigh, nextSend); err != nil {
			t.Fatal(err)
		}
		nextSend++
	}
	for range 3 {
		got, ok, err := rx.TryPop()
		if err != nil || !ok {
			t.Fatalf("TryPop failed: ok=%v err=%v", ok, err)
		}
		if got != nextPop {
			t.Fatalf("got %d, want %d", got, nextPop)
		}
		nextPop++
	}
	for range 30 {
		if err := tx.Send(scheduler.PriorityHigh, nextSend); err != nil {
			t.Fatal(err)
		}
		nextSend++
	}
	for nextPop < nextSend {
		got, ok, err := rx.TryPop()
		if err != nil || !ok {
			t.Fatalf("TryPop failed: ok=%v err=%v", ok, err)
		}
		if got != nextPop {
			t.Fatalf("got %d, want %d", got, nextPop)
		}
		nextPop++
	}
	if !rx.IsEmpty() {
		t.Fatal("queue should be empty after draining wraparound growth test")
	}

	const backlog = 16
	for range backlog {
		if err := tx.Send(scheduler.PriorityHigh, nextSend); err != nil {
			t.Fatal(err)
		}
		nextSend++
	}

	allocs := testing.AllocsPerRun(1000, func() {
		if err := tx.Send(scheduler.PriorityHigh, nextSend); err != nil {
			t.Fatal(err)
		}
		nextSend++
		got, ok, err := rx.TryPop()
		if err != nil || !ok {
			t.Fatalf("TryPop failed: ok=%v err=%v", ok, err)
		}
		if got != nextPop {
			t.Fatalf("got %d, want %d", got, nextPop)
		}
		nextPop++
	})
	if allocs != 0 {
		t.Fatalf("backlog Send+TryPop allocated %.2f allocs/op, want 0", allocs)
	}

	for range backlog {
		got, ok, err := rx.TryPop()
		if err != nil || !ok {
			t.Fatalf("TryPop failed: ok=%v err=%v", ok, err)
		}
		if got != nextPop {
			t.Fatalf("got %d, want %d", got, nextPop)
		}
		nextPop++
	}
	if !rx.IsEmpty() {
		t.Fatal("queue should be empty after draining backlog")
	}
}

func TestQueue_PopReleasesReferences(t *testing.T) {
	type payload struct {
		data [1024]byte
	}
	tx, rx := NewPriorityQueueReceiver[*payload]()
	defer tx.Close()
	defer rx.Close()

	cleaned := make(chan struct{})
	func() {
		first := &payload{}
		runtime.AddCleanup(first, func(ch chan struct{}) {
			close(ch)
		}, cleaned)
		if err := tx.Send(scheduler.PriorityMedium, first); err != nil {
			t.Fatal(err)
		}
		if err := tx.Send(scheduler.PriorityMedium, &payload{}); err != nil {
			t.Fatal(err)
		}
	}()

	func() {
		item, ok, err := rx.TryPop()
		if err != nil || !ok || item == nil {
			t.Fatalf("TryPop failed: item=%v ok=%v err=%v", item, ok, err)
		}
	}()

	deadline := time.Now().Add(5 * time.Second)
	for {
		runtime.GC()
		select {
		case <-cleaned:
			runtime.KeepAlive(tx)
			runtime.KeepAlive(rx)
			return
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("popped element was not garbage collected; ring buffer retained reference")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func BenchmarkPriorityQueueSteadyState(b *testing.B) {
	tx, rx := NewPriorityQueueReceiver[int]()
	defer tx.Close()
	defer rx.Close()

	for i := range 64 {
		if err := tx.Send(scheduler.PriorityMedium, i); err != nil {
			b.Fatal(err)
		}
	}
	for range 64 {
		if _, ok, err := rx.TryPop(); err != nil || !ok {
			b.Fatalf("TryPop failed: ok=%v err=%v", ok, err)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		if err := tx.Send(scheduler.PriorityMedium, i); err != nil {
			b.Fatal(err)
		}
		if _, ok, err := rx.TryPop(); err != nil || !ok {
			b.Fatalf("TryPop failed: ok=%v err=%v", ok, err)
		}
	}
}
