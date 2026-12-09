// Package clock содержит системную реализацию порта Clock.
package clock

import "time"

// System — обычные системные часы.
type System struct{}

// Now возвращает текущее время.
func (System) Now() time.Time {
	return time.Now()
}
