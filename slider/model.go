package slider

import "math"

// Rule says what happens when a moving thumb meets another thumb.
type Rule uint8

const (
	// Swap lets the mover pass the other thumb; the two trade places and the mover takes the
	// other's index.
	Swap Rule = iota
	// Push moves the other thumb along with the mover.
	Push
	// Stop halts the mover at the other thumb and reports a Rejection when the requested value
	// lies past it by more than half a step.
	Stop
)

// Relation returns the rule for thumb mover meeting thumb other; both are indices into the
// sorted values. A nil Relation means Swap for every pair.
type Relation func(mover, other int) Rule

// SwapAll is the relation of an interchangeable min/max pair: every thumb passes every other.
func SwapAll(_, _ int) Rule { return Swap }

// Nested is the relation of nested limits such as hard ⊇ soft: the first and last thumbs are the
// outer pair, the rest are inner. Outer thumbs push inner ones and swap with each other; inner
// thumbs swap with each other and stop at an outer one.
func Nested(n int) Relation {
	outer := func(i int) bool { return i == 0 || i == n-1 }
	return func(mover, other int) Rule {
		switch {
		case outer(mover) && outer(other):
			return Swap
		case outer(mover):
			return Push
		case outer(other):
			return Stop
		default:
			return Swap
		}
	}
}

// Rejection describes a Stop: Thumb was held at Limit, whose value is Value.
type Rejection struct {
	Thumb int
	Limit int
	Value float64
}

// Result is the outcome of Model.Move.
type Result struct {
	// Values are the new sorted values.
	Values []float64
	// Thumb is the moved thumb's index after any swaps.
	Thumb int
	// Changed reports whether any value differs from before.
	Changed bool
	// Rejected reports whether Rejection is set.
	Rejected  bool
	Rejection Rejection
}

// Model is the pure value logic of a slider: range, step and thumb relations.
type Model struct {
	Min, Max float64
	// Step is the value grid; 0 means continuous.
	Step     float64
	Relation Relation
}

func (m Model) rule(mover, other int) Rule {
	if m.Relation == nil {
		return Swap
	}
	return m.Relation(mover, other)
}

// Clamp limits v to [Min, Max].
func (m Model) Clamp(v float64) float64 {
	return math.Max(m.Min, math.Min(m.Max, v))
}

// Snap rounds v to the step grid anchored at Min and clamps it.
func (m Model) Snap(v float64) float64 {
	if m.Step <= 0 {
		return m.Clamp(v)
	}
	n := math.Round((v-m.Min)/m.Step)*m.Step + m.Min
	return m.Clamp(math.Round(n*1e9) / 1e9)
}

// Fraction maps v to [0, 1] across the range.
func (m Model) Fraction(v float64) float64 {
	if m.Max <= m.Min {
		return 0
	}
	return math.Max(0, math.Min(1, (v-m.Min)/(m.Max-m.Min)))
}

// ValueAt maps a fraction of the range back to an unsnapped value.
func (m Model) ValueAt(f float64) float64 {
	return m.Min + math.Max(0, math.Min(1, f))*(m.Max-m.Min)
}

// BigStep is the PageUp/PageDown step: a tenth of the range, at least one step.
func (m Model) BigStep() float64 {
	return math.Max(m.Step, (m.Max-m.Min)/10)
}

// Nearest returns the thumb a track press at value x moves: the closest one, ties going to the
// lower thumb when x is below it and the higher one when x is above.
func (m Model) Nearest(values []float64, x float64) int {
	best, bestD := 0, math.Inf(1)
	n := len(values)
	for k, y := range values {
		d := math.Abs(y - x)
		if x < y {
			d += float64(k) * 1e-6
		} else {
			d += float64(n-1-k) * 1e-6
		}
		if d < bestD {
			best, bestD = k, d
		}
	}
	return best
}

// Move asks thumb i to go to want. Only the moved value snaps; other values move only when
// pushed or swapped. values must be sorted ascending and is not modified.
func (m Model) Move(values []float64, i int, want float64) Result {
	n := len(values)
	out := append([]float64(nil), values...)
	if i < 0 || i >= n {
		return Result{Values: out, Thumb: i}
	}
	t := m.Snap(want)
	if t == values[i] && want == values[i] {
		return Result{Values: out, Thumb: i}
	}
	up := t > values[i] || (t == values[i] && want > values[i])
	work := out
	from := i
	rel := m.rule
	if !up {
		work = mirror(out)
		from = n - 1 - i
		t, want = -t, -want
		rel = func(a, b int) Rule { return m.rule(n-1-a, n-1-b) }
	}
	start := work
	var (
		rej      Rejection
		rejected bool
		pushed   int
		idx      int
	)
	for {
		work = append([]float64(nil), start...)
		var (
			capped  float64
			nextRej Rejection
			hit     bool
		)
		idx, pushed, capped, nextRej, hit = m.sweep(work, from, t, want, rel)
		if hit {
			rej, rejected = nextRej, true
		}
		if capped >= t {
			break
		}
		t = capped
	}
	work[idx] = t
	for k := idx + 1; k <= idx+pushed && k < n; k++ {
		work[k] = math.Max(work[k], t)
	}
	if !up {
		work = mirror(work)
		idx = n - 1 - idx
		if rejected {
			rej = Rejection{Thumb: n - 1 - rej.Thumb, Limit: n - 1 - rej.Limit, Value: -rej.Value}
		}
	}
	if rejected {
		rej.Thumb = idx
	}
	return Result{Values: work, Thumb: idx, Changed: !equal(work, values), Rejected: rejected, Rejection: rej}
}

func (m Model) sweep(work []float64, idx int, t, want float64, rel Relation) (int, int, float64, Rejection, bool) {
	tol := m.Step / 2
	pushed := 0
	for j := idx + 1; j < len(work); j++ {
		r := rel(idx, j)
		if r == Stop {
			if want > work[j]+tol {
				return idx, pushed, math.Min(t, work[j]), Rejection{Thumb: idx, Limit: j, Value: work[j]}, true
			}
			return idx, pushed, math.Min(t, work[j]), Rejection{}, false
		}
		if work[j] >= t {
			for k := j; k < len(work); k++ {
				if rel(idx, k) == Stop {
					if want > work[k]+tol {
						return idx, pushed, t, Rejection{Thumb: idx, Limit: k, Value: work[k]}, true
					}
					break
				}
			}
			break
		}
		if r == Push {
			pushed++
			continue
		}
		v := work[j]
		for k := idx; k < j; k++ {
			work[k] = v
		}
		idx = j
		pushed = 0
	}
	return idx, pushed, t, Rejection{}, false
}

func mirror(v []float64) []float64 {
	n := len(v)
	out := make([]float64, n)
	for k, x := range v {
		out[n-1-k] = -x
	}
	return out
}

func equal(a, b []float64) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if a[k] != b[k] {
			return false
		}
	}
	return true
}
