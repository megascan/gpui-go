package elements

import (
	"image"

	"github.com/megascan/gpui-go"
	"github.com/megascan/gpui-go/a11y"
)

// ResponsivePane observes its own layout bounds and size changes.
type ResponsivePane struct {
	top        gpui.Pixels
	width      gpui.Pixels
	height     gpui.Pixels
	lastBounds gpui.Bounds[gpui.Pixels]
	lastSize   gpui.Size[gpui.Pixels]
	sizeEvents int
}

// Render renders a modal-capable pane that tracks bounds and size changes.
func (p *ResponsivePane) Render(_ *gpui.Window, cx *gpui.Context[ResponsivePane]) gpui.IntoElement {
	return gpui.NewDiv().
		SizeFull().
		Pt(p.top).
		Child(
			gpui.NewDiv().
				ID("pane").
				Role(a11y.RoleDialog).
				AriaModal(true).
				W(p.width).
				H(p.height).
				OnBoundsChanged(cx.ListenerValue(func(this *ResponsivePane, bounds gpui.Bounds[gpui.Pixels], _ *gpui.Window, _ *gpui.Context[ResponsivePane]) {
					this.lastBounds = bounds
				})).
				OnSizeChanged(cx.ListenerValue(func(this *ResponsivePane, size gpui.Size[gpui.Pixels], _ *gpui.Window, _ *gpui.Context[ResponsivePane]) {
					this.lastSize = size
					this.sizeEvents++
				})),
		)
}

// DynamicTexture renders a RenderImage whose pixels are updated in place.
type DynamicTexture struct {
	image *gpui.RenderImage
}

// NewDynamicTexture allocates a 2-frame RenderImage filled with solid BGRA colors.
func NewDynamicTexture() *DynamicTexture {
	return &DynamicTexture{
		image: gpui.NewRenderImage([]gpui.ImageFrame{
			solidBGRAFrame(4, 4, 0, 0, 255, 255),
			solidBGRAFrame(4, 4, 255, 0, 0, 255),
		}),
	}
}

// ReplaceFrame updates frame 0 in place and re-uploads that frame on window.
func (t *DynamicTexture) ReplaceFrame(window *gpui.Window, b, g, r, a uint8) error {
	t.image.SetFrame(0, solidBGRAFrame(4, 4, b, g, r, a))
	return window.UpdateImageFrame(t.image, 0)
}

// ReplaceAllFrames updates every frame and refreshes the atlas on window or across all windows.
func (t *DynamicTexture) ReplaceAllFrames(window *gpui.Window, cx *gpui.App, b, g, r, a uint8) error {
	t.image.SetFrame(0, solidBGRAFrame(4, 4, b, g, r, a))
	t.image.SetFrame(1, solidBGRAFrame(4, 4, r, g, b, a))
	if err := window.UpdateImage(t.image); err != nil {
		return err
	}
	cx.UpdateImage(t.image, window)
	return nil
}

// Render displays frame 0 of the dynamic image.
func (t *DynamicTexture) Render(_ *gpui.Window, _ *gpui.Context[DynamicTexture]) gpui.IntoElement {
	return gpui.NewDiv().
		SizeFull().
		Child(gpui.NewImg(gpui.ImageSourceFromRenderImage(t.image)).W(gpui.Px(16)).H(gpui.Px(16)))
}

func solidBGRAFrame(w, h int, b, g, r, a uint8) gpui.ImageFrame {
	buf := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(buf.Pix); i += 4 {
		buf.Pix[i+0] = b
		buf.Pix[i+1] = g
		buf.Pix[i+2] = r
		buf.Pix[i+3] = a
	}
	return gpui.ImageFrame{Buffer: buf}
}
