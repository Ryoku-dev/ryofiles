// SPDX-FileCopyrightText: 2026 Ryofiles contributors
// SPDX-License-Identifier: GPL-3.0-only

package main

import (
	"image"

	"golang.org/x/image/draw"
)

// thumbnailImage scales a decoded image to fit a size box and applies the EXIF
// orientation afterwards. Orientation runs on the small result, so a 90 degree
// rotation costs a thumbnail sized loop, not a full frame one.
func thumbnailImage(src image.Image, size, orientation int) image.Image {
	if size <= 0 || size > viewMaxSize {
		size = thumbnailSize
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return image.NewNRGBA(image.Rect(0, 0, 1, 1))
	}
	dw, dh := fitThumbnail(w, h, size)
	if size > thumbnailMaxSize && max(w, h) <= size {
		// a view shows the picture itself; blowing it up is the window's choice
		dw, dh = w, h
	}
	var scaled image.Image
	if dw == w && dh == h {
		scaled = src
	} else {
		dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
		draw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, draw.Src, nil)
		scaled = dst
	}
	return orientImage(scaled, orientation)
}

// fitThumbnail fits w by h into a size box. It matches the old ffmpeg filter
// and upscales small images, so an icon still fills its tile.
func fitThumbnail(w, h, size int) (int, int) {
	if w >= h {
		dh := (h*size + w/2) / w
		if dh < 1 {
			dh = 1
		}
		return size, dh
	}
	dw := (w*size + h/2) / h
	if dw < 1 {
		dw = 1
	}
	return dw, size
}

// orientImage applies one EXIF orientation. Values outside 1 to 8 are treated
// as normal, so a bad tag never breaks a preview.
func orientImage(src image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return src
	}
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	var dst *image.NRGBA
	if orientation >= 5 {
		dst = image.NewNRGBA(image.Rect(0, 0, h, w))
	} else {
		dst = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	// Pick the mapping once per call. A switch inside the pixel loop would
	// re-decide it for every pixel.
	var mapPoint func(x, y int) (int, int)
	switch orientation {
	case 2: // flip horizontal
		mapPoint = func(x, y int) (int, int) { return w - 1 - x, y }
	case 3: // rotate 180
		mapPoint = func(x, y int) (int, int) { return w - 1 - x, h - 1 - y }
	case 4: // flip vertical
		mapPoint = func(x, y int) (int, int) { return x, h - 1 - y }
	case 5: // transpose
		mapPoint = func(x, y int) (int, int) { return y, x }
	case 6: // rotate 90 clockwise
		mapPoint = func(x, y int) (int, int) { return h - 1 - y, x }
	case 7: // transverse
		mapPoint = func(x, y int) (int, int) { return h - 1 - y, w - 1 - x }
	case 8: // rotate 270 clockwise
		mapPoint = func(x, y int) (int, int) { return y, w - 1 - x }
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := mapPoint(x, y)
			dst.Set(dx, dy, src.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return dst
}
