package gpui

import "testing"

func TestApp_ReduceMotionFollowsSystemUntilOverridden(t *testing.T) {
	RunTest(t, func(tc *TestRun) {
		cx := tc.Cx()
		read := func() (bool, bool) {
			var reduce, system bool
			cx.Update(func(cx *App) { reduce, system = cx.ReduceMotion(), cx.SystemReduceMotion() })
			return reduce, system
		}
		if reduce, system := read(); reduce || system {
			t.Fatalf("initial = %v, %v; want false, false", reduce, system)
		}

		cx.SimulateSystemReduceMotion(true)
		if reduce, system := read(); !reduce || !system {
			t.Fatalf("after system on = %v, %v; want true, true", reduce, system)
		}

		cx.Update(func(cx *App) { cx.SetReduceMotion(false) })
		cx.SimulateSystemReduceMotion(false)
		cx.SimulateSystemReduceMotion(true)
		if reduce, system := read(); reduce || !system {
			t.Fatalf("overridden = %v, %v; want false, true", reduce, system)
		}

		cx.Update(func(cx *App) { cx.FollowSystemReduceMotion() })
		if reduce, _ := read(); !reduce {
			t.Fatal("FollowSystemReduceMotion did not pick up the system value")
		}
		cx.SimulateSystemReduceMotion(false)
		if reduce, _ := read(); reduce {
			t.Fatal("system change after FollowSystemReduceMotion was ignored")
		}
	})
}
