package gpui

import "testing"

func TestWindow_OutsideOnlyDropShadowCarriesTheElementAndPaintsTheBlurredExtent(t *testing.T) {
	windowTestRunPaint(t, func(t *testing.T, window *Window) {
		bounds := NewBounds(NewPoint(Px(30.), Px(40.)), NewSize(Px(40.), Px(20.)))
		radii := Corners[Pixels]{TopLeft: Px(6.), TopRight: Px(6.), BottomRight: Px(6.), BottomLeft: Px(6.)}
		shadow := NewBoxShadow(Px(2.), Px(4.), Red()).BlurRadius(Px(5.)).SpreadRadius(Px(1.))
		window.nextFrame.scene.Clear()
		window.PaintDropShadows(bounds, radii, []BoxShadow{shadow, shadow.ClipOutside()})
		shadows := window.nextFrame.scene.Shadows
		if len(shadows) != 2 {
			t.Fatalf("shadows = %d", len(shadows))
		}
		plain, clipped := shadows[0], shadows[1]
		if plain.Inset != 0 || clipped.Inset != shadowOutsideOnly {
			t.Fatalf("modes = %d, %d", plain.Inset, clipped.Inset)
		}
		scale := window.ScaleFactor()
		if clipped.Bounds != window.coverBounds(bounds) {
			t.Fatalf("clip bounds = %v, want the element %v", clipped.Bounds, window.coverBounds(bounds))
		}
		if clipped.CornerRadii.TopLeft != Px(6.).Scale(scale) {
			t.Fatalf("clip radii = %v", clipped.CornerRadii)
		}
		if clipped.ShapeBounds != plain.ShapeBounds || clipped.ShapeCornerRadii != plain.ShapeCornerRadii {
			t.Fatal("clipping changed the blurred shape")
		}
		if got := (PrimitiveShadow{clipped}).Bounds(); got != plain.Bounds {
			t.Fatalf("painted extent = %v, want %v", got, plain.Bounds)
		}
	})
}

func TestBoxShadow_InsetIgnoresOutsideOnly(t *testing.T) {
	windowTestRunPaint(t, func(t *testing.T, window *Window) {
		bounds := NewBounds(NewPoint(Px(30.), Px(40.)), NewSize(Px(40.), Px(20.)))
		shadow := NewBoxShadow(Px(0.), Px(0.), Red()).BlurRadius(Px(4.)).Inset().ClipOutside()
		window.nextFrame.scene.Clear()
		window.PaintDropShadows(bounds, Corners[Pixels]{}, []BoxShadow{shadow})
		window.PaintInsetShadows(bounds, Corners[Pixels]{}, []BoxShadow{shadow})
		shadows := window.nextFrame.scene.Shadows
		if len(shadows) != 1 || shadows[0].Inset != 1 {
			t.Fatalf("shadows = %+v", shadows)
		}
	})
}
