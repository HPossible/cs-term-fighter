package gamemap

import "math"

// Vec2 is a continuous world coordinate (authoritative position).
type Vec2 struct {
	X float64
	Y float64
}

func (a Vec2) Add(b Vec2) Vec2 {
	return Vec2{X: a.X + b.X, Y: a.Y + b.Y}
}

func (a Vec2) Mul(s float64) Vec2 {
	return Vec2{X: a.X * s, Y: a.Y * s}
}

func (a Vec2) Len() float64 {
	return math.Hypot(a.X, a.Y)
}

func (a Vec2) Normalize() Vec2 {
	l := a.Len()
	if l <= 1e-9 {
		return Vec2{}
	}
	return Vec2{X: a.X / l, Y: a.Y / l}
}
