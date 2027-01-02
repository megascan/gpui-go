package ios

import (
	"math"

	"github.com/megascan/gpui-go/a11y"
	"github.com/megascan/gpui-go/a11y/consumer"
)

// Rect is a container-space rectangle in UIKit points.
type Rect struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Point is a container-space point in UIKit points.
type Point struct {
	X float64
	Y float64
}

// EffectiveScaleFactor returns scale when finite and positive, otherwise 1.0.
func EffectiveScaleFactor(scale float64) float64 {
	if scale <= 0 || math.IsNaN(scale) || math.IsInf(scale, 0) {
		return 1.0
	}
	return scale
}

// RectToContainerSpace converts an AccessKit bounding box in physical pixels into UIKit
// container-space points using scaleFactor.
func RectToContainerSpace(rect a11y.Rect, scaleFactor float64) Rect {
	scale := EffectiveScaleFactor(scaleFactor)
	width := rect.Width() / scale
	height := rect.Height() / scale
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	return Rect{
		X:      rect.X0 / scale,
		Y:      rect.Y0 / scale,
		Width:  width,
		Height: height,
	}
}

// NodeFrameInContainerSpace returns node's bounding box in UIKit container-space points.
func NodeFrameInContainerSpace(node *consumer.Node, scaleFactor float64) (Rect, bool) {
	bbox, ok := node.BoundingBox()
	if !ok {
		return Rect{}, false
	}
	return RectToContainerSpace(bbox, scaleFactor), true
}

// PointFromContainerSpace converts a UIKit container-space point in points into node's
// local AccessKit coordinate space in physical pixels.
func PointFromContainerSpace(point Point, node consumer.Node, scaleFactor float64) a11y.Point {
	scale := EffectiveScaleFactor(scaleFactor)
	p := a11y.NewPoint(point.X*scale, point.Y*scale)
	return node.Transform().Inverse().MulPoint(p)
}
