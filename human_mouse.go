package playwright

import (
	"math"
	"math/rand/v2"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// Human pointer travel. Upstream moves the pointer in one jump: a click on a
// locator produces a single mousemove at the target and a mousedown and
// mouseup in the same millisecond. A page that watches the pointer sees no
// travel at all. With the human pointer on, which is the default here, every
// pointer action first travels from where the pointer is to where it acts:
//
//   - Mouse.Move without Steps travels instead of jumping.
//   - Mouse.Click and Mouse.Dblclick travel to the point, then press.
//   - Click, Dblclick, Hover, Check, Uncheck and SetChecked on a page, frame
//     or locator travel to a point inside the element, then act there.
//     The same calls on an ElementHandle are left as upstream has them.
//
// An explicit Steps option keeps the upstream behavior for that call, as does
// Force or Trial on an element action. SetHumanMouse(false) or the
// environment variable PATCHRIGHT_HUMAN_MOUSE=0 turns it off for the process.

var humanMouseOff atomic.Bool

func init() {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PATCHRIGHT_HUMAN_MOUSE"))) {
	case "0", "false", "off", "no":
		humanMouseOff.Store(true)
	}
}

// SetHumanMouse turns the human pointer travel on or off for the process. It
// is on unless PATCHRIGHT_HUMAN_MOUSE=0 was set at start.
func SetHumanMouse(on bool) {
	humanMouseOff.Store(!on)
}

// HumanMouse reports whether pointer actions travel like a hand moves them.
func HumanMouse() bool {
	return !humanMouseOff.Load()
}

// humanPoint is one mousemove of a travel and when it is due after the start.
type humanPoint struct {
	x, y float64
	at   time.Duration
}

// humanPath is the travel from one point to another. Long travels sometimes
// run a few pixels past the target and come back, the way a hand corrects.
// The last point is always exactly the target.
func humanPath(fx, fy, tx, ty float64) []humanPoint {
	dist := math.Hypot(tx-fx, ty-fy)
	if dist < 1 {
		return []humanPoint{{x: tx, y: ty}}
	}
	if dist > 250 && rand.Float64() < 0.2 {
		over := 4 + rand.Float64()*10
		ox := math.Round(tx + (tx-fx)/dist*over + rand.NormFloat64()*2)
		oy := math.Round(ty + (ty-fy)/dist*over + rand.NormFloat64()*2)
		path := humanSegment(fx, fy, ox, oy)
		pause := path[len(path)-1].at + time.Duration(40+rand.IntN(70))*time.Millisecond
		for _, p := range humanSegment(ox, oy, tx, ty) {
			p.at += pause
			path = append(path, p)
		}
		return path
	}
	return humanSegment(fx, fy, tx, ty)
}

// humanSegment is one stroke: a slightly bent curve, slow at both ends and
// fastest a little before the middle, with a faint tremor. Points are whole
// pixels, as a real pointer reports them, except the last one.
func humanSegment(fx, fy, tx, ty float64) []humanPoint {
	dx, dy := tx-fx, ty-fy
	dist := math.Hypot(dx, dy)
	if dist < 1 {
		return []humanPoint{{x: tx, y: ty}}
	}

	// Fitts-like duration: longer travels take longer, but not in proportion.
	ms := 90 * math.Log2(dist/15+1)
	if dist > 100 {
		ms += 60
	}
	ms *= 0.8 + rand.Float64()*0.6
	ms = math.Min(math.Max(ms, 16), 1400)
	dur := time.Duration(ms * float64(time.Millisecond))

	// One mousemove every 8 to 14 ms, the rate a browser reports a mouse at.
	n := int(ms / (8 + rand.Float64()*6))
	n = min(max(n, 1), 140)

	ux, uy := dx/dist, dy/dist
	px, py := -uy, ux
	bend := math.Min(math.Max(rand.NormFloat64()*0.08, -0.2), 0.2) * dist
	a1 := dist * (0.2 + rand.Float64()*0.2)
	a2 := dist * (0.6 + rand.Float64()*0.2)
	b1 := bend * (0.6 + rand.Float64()*0.8)
	b2 := bend * (0.6 + rand.Float64()*0.8)
	c1x, c1y := fx+ux*a1+px*b1, fy+uy*a1+py*b1
	c2x, c2y := fx+ux*a2+px*b2, fy+uy*a2+py*b2

	skew := 0.82 + rand.Float64()*0.14
	tremor := math.Min(0.6, dist/200)
	var wx, wy float64

	path := make([]humanPoint, 0, n)
	lastX, lastY := math.Round(fx), math.Round(fy)
	for i := 1; i <= n; i++ {
		t := float64(i) / float64(n)
		at := time.Duration(float64(dur) * t)
		if i == n {
			path = append(path, humanPoint{x: tx, y: ty, at: at})
			break
		}
		// Minimum-jerk progress, skewed so the peak speed comes early.
		s := math.Pow(t, skew)
		s = s * s * s * (10 - 15*s + 6*s*s)
		r := 1 - s
		x := r*r*r*fx + 3*r*r*s*c1x + 3*r*s*s*c2x + s*s*s*tx
		y := r*r*r*fy + 3*r*r*s*c1y + 3*r*s*s*c2y + s*s*s*ty
		wx = 0.7*wx + 0.3*rand.NormFloat64()*tremor
		wy = 0.7*wy + 0.3*rand.NormFloat64()*tremor
		x = math.Max(0, math.Round(x+wx))
		y = math.Max(0, math.Round(y+wy))
		// A pointer that did not leave its pixel reports nothing.
		if x == lastX && y == lastY {
			continue
		}
		lastX, lastY = x, y
		path = append(path, humanPoint{x: x, y: y, at: at})
	}
	return path
}

// humanPressDelay is how long a finger holds the button in a click.
func humanPressDelay() *float64 {
	return Float(float64(45 + rand.IntN(70)))
}

// travel moves the pointer to a point the way a hand does. The caller holds
// no lock.
func (m *mouseImpl) travel(x, y float64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.known {
		// The pointer has not been anywhere on this page yet: it comes in
		// over the top edge, where the tabs and the address bar are.
		w := 1280.0
		if m.page != nil {
			if size := m.page.ViewportSize(); size != nil && size.Width > 0 {
				w = float64(size.Width)
			}
		}
		ex := math.Round(w * (0.15 + rand.Float64()*0.7))
		ey := float64(rand.IntN(4))
		if err := m.send(ex, ey); err != nil {
			return err
		}
	}
	start := time.Now()
	for _, p := range humanPath(m.x, m.y, x, y) {
		if wait := p.at - time.Since(start); wait > 0 {
			time.Sleep(wait)
		}
		if err := m.send(p.x, p.y); err != nil {
			return err
		}
	}
	return nil
}

// send is one mousemove. The caller holds the lock.
func (m *mouseImpl) send(x, y float64) error {
	if _, err := m.channel.Send("mouseMove", map[string]any{"x": x, "y": y}); err != nil {
		return err
	}
	m.x, m.y, m.known = x, y, true
	return nil
}

// humanSettle is the short rest of the pointer on its target before the press.
func humanSettle() {
	time.Sleep(time.Duration(40+rand.IntN(90)) * time.Millisecond)
}

// humanApproach moves the pointer onto the element an action is about to use
// and returns the position and timeout the action should be sent with. An
// element that does not become visible inside the timeout is the error the
// action itself would end with. An element that cannot be measured is no
// error: the action then runs as upstream runs it, inside what is left of
// the time budget.
func (f *frameImpl) humanApproach(selector string, position *Position, strict, force, trial *bool, timeout *float64) (*Position, *float64, error) {
	if !HumanMouse() || f.page == nil || f.page.mouse == nil {
		return position, timeout, nil
	}
	if (force != nil && *force) || (trial != nil && *trial) {
		return position, timeout, nil
	}
	budget := resolveTimeout(f.page.timeoutSettings, timeout)
	var deadline time.Time
	if *budget > 0 {
		deadline = time.Now().Add(time.Duration(*budget * float64(time.Millisecond)))
	}
	// left is what remains of the budget. Zero means no limit to the driver,
	// so a spent budget is 1 ms.
	left := func() *float64 {
		if deadline.IsZero() {
			return budget
		}
		return Float(math.Max(1, float64(time.Until(deadline).Milliseconds())))
	}

	handle, err := f.WaitForSelector(selector, FrameWaitForSelectorOptions{
		State:   WaitForSelectorStateVisible,
		Strict:  strict,
		Timeout: budget,
	})
	if err != nil {
		// The element did not show up inside the budget. The action would
		// wait for it again and fail the same way: this is its error.
		return position, timeout, err
	}
	if handle == nil {
		return position, left(), nil
	}
	defer func() { _ = handle.Dispose() }()
	if err := handle.ScrollIntoViewIfNeeded(ElementHandleScrollIntoViewIfNeededOptions{Timeout: left()}); err != nil {
		return position, left(), nil
	}
	box, err := handle.BoundingBox()
	if err != nil || box == nil || box.Width < 1 || box.Height < 1 {
		return position, left(), nil
	}

	at := position
	tx, ty := box.X+box.Width/2, box.Y+box.Height/2
	if at != nil {
		tx, ty = box.X+at.X, box.Y+at.Y
	} else {
		// A hand does not hit the exact middle. Use a point near it, but only
		// when that point really is the element: a link that wraps over two
		// lines has a box with holes in it.
		pick := Position{
			X: math.Round(box.Width * (0.5 + math.Min(math.Max(rand.NormFloat64()*0.1, -0.25), 0.25))),
			Y: math.Round(box.Height * (0.5 + math.Min(math.Max(rand.NormFloat64()*0.1, -0.25), 0.25))),
		}
		hit, err := handle.Evaluate(humanHitJS, map[string]any{"x": pick.X, "y": pick.Y})
		if ok, _ := hit.(bool); err == nil && ok {
			at = &pick
			tx, ty = box.X+pick.X, box.Y+pick.Y
		}
	}
	if err := f.page.mouse.travel(tx, ty); err != nil {
		return position, left(), nil
	}
	humanSettle()
	return at, left(), nil
}

const humanHitJS = `(el, p) => {
	const r = el.getBoundingClientRect();
	const root = el.getRootNode && el.getRootNode().elementFromPoint ? el.getRootNode() : el.ownerDocument;
	const t = root.elementFromPoint(r.left + p.x, r.top + p.y);
	return !!t && (t === el || el.contains(t));
}`
