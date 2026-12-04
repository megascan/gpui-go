package slider

import (
	"math"
	"slices"
	"testing"
)

func protoSnap(m Model, x float64) float64 {
	v := math.Round((x-m.Min)/m.Step)*m.Step + m.Min
	return math.Max(m.Min, math.Min(m.Max, math.Round(v*1e4)/1e4))
}

func protoQuad(m Model, in []float64, i int, want float64) ([]float64, int, bool, int, int) {
	v := slices.Clone(in)
	n := protoSnap(m, want)
	hard := i == 0 || i == 3
	errOn, ei, ej := false, 0, 0
	clamp := func(x, a, b float64) float64 { return math.Max(a, math.Min(b, x)) }
	if hard {
		switch {
		case i == 0 && n > v[3]:
			v[0] = v[3]
			v[3] = n
			i = 3
		case i == 3 && n < v[0]:
			v[3] = v[0]
			v[0] = n
			i = 0
		default:
			v[i] = n
		}
		v[1] = clamp(v[1], v[0], v[3])
		v[2] = clamp(v[2], v[0], v[3])
	} else {
		if want < v[0]-m.Step/2 {
			errOn, ej = true, 0
		} else if want > v[3]+m.Step/2 {
			errOn, ej = true, 3
		}
		n = clamp(n, v[0], v[3])
		switch {
		case i == 1 && n > v[2]:
			v[1] = v[2]
			v[2] = n
			i = 2
		case i == 2 && n < v[1]:
			v[2] = v[1]
			v[1] = n
			i = 1
		default:
			v[i] = n
		}
		ei = i
	}
	return v, i, errOn, ei, ej
}

func protoPair(in []float64, th int, val float64) ([]float64, int) {
	v := slices.Clone(in)
	switch {
	case th == 0 && val > v[1]:
		v = []float64{v[1], val}
		th = 1
	case th == 1 && val < v[0]:
		v = []float64{val, v[0]}
		th = 0
	default:
		v[th] = val
	}
	return v, th
}

func TestModel_QuadMatchesPrototype(t *testing.T) {
	m := Model{Min: 1, Max: 8, Step: 1, Relation: Nested(4)}
	cases := 0
	for a := 1.0; a <= 8; a++ {
		for b := a; b <= 8; b++ {
			for c := b; c <= 8; c++ {
				for d := c; d <= 8; d++ {
					v := []float64{a, b, c, d}
					for i := range 4 {
						for want := 0.0; want <= 9; want += 0.25 {
							got := m.Move(v, i, want)
							pv, pi, perr, pei, pej := protoQuad(m, v, i, want)
							cases++
							if !slices.Equal(got.Values, pv) || got.Thumb != pi || got.Rejected != perr ||
								(perr && (got.Rejection.Thumb != pei || got.Rejection.Limit != pej)) {
								t.Fatalf("v=%v i=%d want=%v: got %v th=%d rej=%v %+v; proto %v th=%d rej=%v %d/%d",
									v, i, want, got.Values, got.Thumb, got.Rejected, got.Rejection, pv, pi, perr, pei, pej)
							}
						}
					}
				}
			}
		}
	}
	if cases == 0 {
		t.Fatal("no cases")
	}
}

func TestModel_PairMatchesPrototype(t *testing.T) {
	m := Model{Min: 1, Max: 30, Step: 1}
	for a := 1.0; a <= 30; a++ {
		for b := a; b <= 30; b++ {
			v := []float64{a, b}
			for th := range 2 {
				for want := 1.0; want <= 30; want++ {
					got := m.Move(v, th, want)
					pv, pth := protoPair(v, th, want)
					if !slices.Equal(got.Values, pv) || (got.Changed && got.Thumb != pth) || got.Rejected {
						t.Fatalf("v=%v th=%d want=%v: got %v th=%d; proto %v th=%d", v, th, want, got.Values, got.Thumb, pv, pth)
					}
				}
			}
		}
	}
}

func TestModel_SnapOnlyMovedThumb(t *testing.T) {
	m := Model{Min: 0, Max: 10, Step: 1}
	got := m.Move([]float64{2.4, 7.6}, 0, 3.2)
	check(t, "values", got.Values, []float64{3, 7.6})
	got = m.Move([]float64{2.4, 7.6}, 1, 7.6+m.Step)
	check(t, "keyboard step", got.Values, []float64{2.4, 9})
	check(t, "snap 0.1", Model{Min: 0, Max: 1, Step: 0.1}.Snap(0.30000000004), 0.3)
}

func TestModel_PushChainAndStop(t *testing.T) {
	m := Model{Min: 0, Max: 10, Step: 1, Relation: func(mover, _ int) Rule {
		if mover == 0 {
			return Push
		}
		return Stop
	}}
	got := m.Move([]float64{1, 2, 3}, 0, 5)
	check(t, "push chain", got.Values, []float64{5, 5, 5})
	got = m.Move([]float64{1, 2, 3}, 1, 9)
	check(t, "stop", got.Values, []float64{1, 3, 3})
	check(t, "rejected", got.Rejected, true)
	check(t, "rejection", got.Rejection, Rejection{Thumb: 1, Limit: 2, Value: 3})
	got = m.Move([]float64{1, 3, 3}, 1, 3.4)
	check(t, "within half step", got.Rejected, false)
}

func TestModel_NearestTies(t *testing.T) {
	m := Model{Min: 0, Max: 10, Step: 1}
	check(t, "below stack", m.Nearest([]float64{5, 5}, 3), 0)
	check(t, "above stack", m.Nearest([]float64{5, 5}, 7), 1)
	check(t, "middle tie", m.Nearest([]float64{4, 6}, 5), 0)
	check(t, "closest", m.Nearest([]float64{1, 4, 6, 9}, 8), 3)
}

func check[T any](t *testing.T, name string, got, want T) {
	t.Helper()
	if !equalAny(got, want) {
		t.Fatalf("%s: got %v, want %v", name, got, want)
	}
}

func equalAny[T any](a, b T) bool {
	switch x := any(a).(type) {
	case []float64:
		y, _ := any(b).([]float64)
		return slices.Equal(x, y)
	default:
		return any(a) == any(b)
	}
}
