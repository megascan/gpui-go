//go:build darwin && amd64

package mtl

import "github.com/megascan/gpui-go/internal/apple/objc"

var msgSendCopyBufToTex func(
	id objc.ID,
	sel objc.SEL,
	sourceBuffer objc.ID,
	sourceOffset uint,
	sourceBytesPerRow uint,
	sourceBytesPerImage uint,
	sourceSize Size,
	destinationTexture objc.ID,
	destinationSlice uint,
	destinationLevel uint,
	destinationOrigin Origin,
)

func bindBlitMsgSend() {
	objc.BindMsgSend(&msgSendCopyBufToTex)
}

func copyFromBufferToTexture(
	id objc.ID,
	sel objc.SEL,
	sourceBuffer objc.ID,
	sourceOffset uint,
	sourceBytesPerRow uint,
	sourceBytesPerImage uint,
	sourceSize Size,
	destinationTexture objc.ID,
	destinationSlice uint,
	destinationLevel uint,
	destinationOrigin Origin,
) {
	msgSendCopyBufToTex(
		id,
		sel,
		sourceBuffer,
		sourceOffset,
		sourceBytesPerRow,
		sourceBytesPerImage,
		sourceSize,
		destinationTexture,
		destinationSlice,
		destinationLevel,
		destinationOrigin,
	)
}
