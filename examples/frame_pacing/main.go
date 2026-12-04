package main

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/platform"
)

// FramePacing requests an animation frame on every render and reports the frame rate.
type FramePacing struct {
	start        time.Time
	secondStart  time.Time
	lastFrame    time.Time
	frames       int
	secondFrames int
	maxGap       time.Duration
	samples      []int
}

func (f *FramePacing) recordFrame(window *gpui.Window, cx *gpui.App) {
	now := time.Now()
	if f.start.IsZero() {
		f.start, f.secondStart = now, now
	} else if gap := now.Sub(f.lastFrame); gap > f.maxGap {
		f.maxGap = gap
	}
	f.lastFrame = now
	f.frames++
	f.secondFrames++
	if now.Sub(f.secondStart) >= time.Second {
		fps := float64(f.secondFrames) / now.Sub(f.secondStart).Seconds()
		refresh := "unknown"
		if interval, ok := window.RefreshInterval(cx); ok && interval > 0 {
			refresh = fmt.Sprintf("%.2f Hz", float64(time.Second)/float64(interval))
		}
		fmt.Fprintf(os.Stderr, "frame_pacing: %.1f fps, max gap %v, active %v, power %v, display refresh %s\n",
			fps, f.maxGap.Round(10*time.Microsecond), window.IsWindowActive(), cx.PowerMode(), refresh)
		f.samples = append(f.samples, int(fps+0.5))
		f.secondStart, f.secondFrames, f.maxGap = now, 0, 0
	}
}

// Render renders the view and, unless FRAME_PACING_IDLE is set, requests the next animation frame.
func (f *FramePacing) Render(window *gpui.Window, cx *gpui.Context[FramePacing]) gpui.IntoElement {
	f.recordFrame(window, cx.App)
	if os.Getenv("FRAME_PACING_IDLE") == "" {
		window.RequestAnimationFrame()
	}
	offset := float32(f.frames % 400)
	return gpui.NewDiv().
		Size(gpui.Px(500.0)).
		Bg(gpui.Rgb(0x202020)).
		Child(
			gpui.NewDiv().
				Absolute().
				Top(gpui.Px(230.0)).
				Left(gpui.Px(offset)).
				Size(gpui.Px(40.0)).
				Bg(gpui.Rgb(0x4e9fff)),
		)
}

func runSeconds() time.Duration {
	if value, err := strconv.ParseFloat(os.Getenv("FRAME_PACING_SECONDS"), 64); err == nil && value > 0 {
		return time.Duration(value * float64(time.Second))
	}
	return 3 * time.Second
}

func runExample() {
	platform.Application().Run(func(cx *gpui.App) {
		bounds := gpui.BoundsCentered(gpui.None[gpui.DisplayID](), gpui.NewSize(gpui.Px(500.0), gpui.Px(500.0)), cx)
		options := gpui.DefaultWindowOptions()
		options.WindowBounds = gpui.Some(gpui.WindowBoundsWindowed(bounds))
		var view gpui.Entity[FramePacing]
		if _, err := cx.OpenWindow(options, func(_ *gpui.Window, cx *gpui.App) gpui.Entity[FramePacing] {
			view = cx.New(func(_ *gpui.Context[FramePacing]) *FramePacing { return &FramePacing{} })
			return view
		}); err != nil {
			panic(err)
		}
		duration := runSeconds()
		cx.Spawn(func(cx *gpui.AsyncApp) (struct{}, error) {
			if _, err := cx.BackgroundExecutor().Timer(duration).Await(cx); err != nil {
				return struct{}{}, err
			}
			cx.Update(func(cx *gpui.App) {
				state := view.Read(cx)
				fmt.Fprintf(os.Stderr, "frame_pacing: total %d frames in %v, per-second %v\n", state.frames, duration, state.samples)
				cx.Quit()
			})
			return struct{}{}, nil
		}).Detach()
	})
}

func main() {
	runExample()
}
