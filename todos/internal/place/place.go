package place

import "image"

// ax and ay are in the range [0..1]: (0,0) aligns the left,top corners of the
// rectangles and (1,1) aligns the right,bottom corners.
func Place(rect image.Rectangle, size image.Point, ax, ay float32) image.Rectangle {
	px, py := rect.Min.X+int(ax*float32(rect.Dx()-size.X)), rect.Min.Y+int(ay*float32(rect.Dy()-size.Y))
	return image.Rect(px, py, px+size.X, py+size.Y)
}
