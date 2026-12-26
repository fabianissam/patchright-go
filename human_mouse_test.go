package playwright

import (
	"math"
	"testing"
	"time"
)

func TestHumanPathEndsOnTarget(t *testing.T) {
	for i := 0; i < 500; i++ {
		path := humanPath(40, 60, 900.5, 480.25)
		last := path[len(path)-1]
		if last.x != 900.5 || last.y != 480.25 {
			t.Fatalf("path ends at %v,%v", last.x, last.y)
		}
	}
}

func TestHumanPathLooksLikeAHand(t *testing.T) {
	const fx, fy, tx, ty = 100.0, 100.0, 900.0, 500.0
	dist := math.Hypot(tx-fx, ty-fy)
	bent := 0
	for i := 0; i < 300; i++ {
		path := humanPath(fx, fy, tx, ty)
		if len(path) < 15 {
			t.Fatalf("only %d moves over %v px", len(path), dist)
		}
		total := path[len(path)-1].at
		if total < 250*time.Millisecond || total > 3*time.Second {
			t.Fatalf("travel took %v", total)
		}
		px, py := fx, fy
		var at time.Duration
		off := 0.0
		for _, p := range path {
			if p.at < at {
				t.Fatalf("time runs backwards: %v after %v", p.at, at)
			}
			if step := math.Hypot(p.x-px, p.y-py); step > dist/4 {
				t.Fatalf("jump of %v px in one move", step)
			}
			// Distance from the straight line between start and target.
			d := math.Abs((ty-fy)*p.x-(tx-fx)*p.y+tx*fy-ty*fx) / dist
			off = math.Max(off, d)
			px, py, at = p.x, p.y, p.at
		}
		if off > 3 {
			bent++
		}
		if off > dist*0.35 {
			t.Fatalf("path strays %v px from the line", off)
		}
	}
	if bent < 200 {
		t.Fatalf("only %d of 300 paths leave the straight line", bent)
	}
}

func TestHumanPathShortMoveIsShort(t *testing.T) {
	for i := 0; i < 200; i++ {
		path := humanPath(300, 300, 306, 303)
		if len(path) > 8 {
			t.Fatalf("%d moves for 7 px", len(path))
		}
		if total := path[len(path)-1].at; total > 120*time.Millisecond {
			t.Fatalf("7 px took %v", total)
		}
	}
	if path := humanPath(10, 10, 10, 10); len(path) != 1 || path[0].x != 10 || path[0].y != 10 {
		t.Fatalf("no travel should be one move, got %v", path)
	}
}
