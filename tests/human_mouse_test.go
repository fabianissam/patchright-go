package playwright_test

import (
	"math"
	"testing"

	"github.com/fabianissam/patchright-go"
	"github.com/stretchr/testify/require"
)

// recordPointerJS keeps every pointer event the page sees, with its time.
const recordPointerJS = `() => {
	window.__ptr = [];
	for (const type of ['mousemove', 'mousedown', 'mouseup', 'click']) {
		document.addEventListener(type, e => {
			window.__ptr.push({type, x: e.clientX, y: e.clientY, t: performance.now()});
		}, true);
	}
}`

type pointerEvent struct {
	Type string
	X, Y float64
	T    float64
}

func pointerEvents(t *testing.T) []pointerEvent {
	t.Helper()
	raw, err := page.Evaluate(`() => window.__ptr`)
	require.NoError(t, err)
	var out []pointerEvent
	for _, item := range raw.([]any) {
		m := item.(map[string]any)
		out = append(out, pointerEvent{
			Type: m["type"].(string),
			X:    number(m["x"]),
			Y:    number(m["y"]),
			T:    number(m["t"]),
		})
	}
	return out
}

func number(v any) float64 {
	switch n := v.(type) {
	case int:
		return float64(n)
	case float64:
		return n
	}
	return math.NaN()
}

const humanMousePage = `<body style="margin:0;height:2000px">
<button id="near" style="position:absolute;left:820px;top:430px;width:160px;height:48px"
  onclick="document.body.dataset.hit=(+document.body.dataset.hit||0)+1">go</button>
<input id="box" type="checkbox" style="position:absolute;left:200px;top:600px;width:20px;height:20px">
<button id="far" style="position:absolute;left:300px;top:1700px;width:160px;height:48px"
  onclick="document.body.dataset.far=1">far</button>
</body>`

func TestHumanMouseLocatorClickTravels(t *testing.T) {
	BeforeEach(t)
	require.True(t, playwright.HumanMouse())
	require.NoError(t, page.SetContent(humanMousePage))
	require.NoError(t, page.Mouse().Move(60, 80))
	_, err := page.Evaluate(recordPointerJS)
	require.NoError(t, err)

	require.NoError(t, page.Locator("#near").Click())

	hit, err := page.Evaluate(`() => +document.body.dataset.hit`)
	require.NoError(t, err)
	require.Equal(t, 1, hit)

	events := pointerEvents(t)
	var moves []pointerEvent
	var down, up, click *pointerEvent
	for i := range events {
		switch events[i].Type {
		case "mousemove":
			if down == nil {
				moves = append(moves, events[i])
			}
		case "mousedown":
			down = &events[i]
		case "mouseup":
			up = &events[i]
		case "click":
			click = &events[i]
		}
	}
	require.NotNil(t, down)
	require.NotNil(t, up)
	require.NotNil(t, click)
	require.Greater(t, len(moves), 12, "the pointer must travel to the button, not jump")

	// No move covers more than a fifth of the way, and the way takes time.
	px, py := 60.0, 80.0
	for _, m := range moves {
		require.Less(t, math.Hypot(m.X-px, m.Y-py), 200.0)
		px, py = m.X, m.Y
	}
	require.Greater(t, moves[len(moves)-1].T-moves[0].T, 150.0)

	// The press lands inside the button and is held like a finger holds it.
	require.GreaterOrEqual(t, down.X, 820.0)
	require.LessOrEqual(t, down.X, 980.0)
	require.GreaterOrEqual(t, down.Y, 430.0)
	require.LessOrEqual(t, down.Y, 478.0)
	require.GreaterOrEqual(t, up.T-down.T, 30.0)
}

func TestHumanMouseScrollsToFarElement(t *testing.T) {
	BeforeEach(t)
	require.NoError(t, page.SetContent(humanMousePage))
	require.NoError(t, page.Locator("#far").Click())
	far, err := page.Evaluate(`() => document.body.dataset.far === "1"`)
	require.NoError(t, err)
	require.Equal(t, true, far)
}

func TestHumanMouseCheckAndHover(t *testing.T) {
	BeforeEach(t)
	require.NoError(t, page.SetContent(humanMousePage))
	_, err := page.Evaluate(recordPointerJS)
	require.NoError(t, err)

	require.NoError(t, page.Locator("#box").Check())
	checked, err := page.Locator("#box").IsChecked()
	require.NoError(t, err)
	require.True(t, checked)

	before := len(pointerEvents(t))
	require.NoError(t, page.Locator("#near").Hover())
	events := pointerEvents(t)
	require.Greater(t, len(events)-before, 8)
	last := events[len(events)-1]
	require.Equal(t, "mousemove", last.Type)
	require.GreaterOrEqual(t, last.X, 820.0)
	require.LessOrEqual(t, last.X, 980.0)
}

func TestHumanMouseMoveAndClickAtPoint(t *testing.T) {
	BeforeEach(t)
	require.NoError(t, page.SetContent(humanMousePage))
	require.NoError(t, page.Mouse().Move(100, 100))
	_, err := page.Evaluate(recordPointerJS)
	require.NoError(t, err)

	require.NoError(t, page.Mouse().Move(700, 500))
	events := pointerEvents(t)
	require.Greater(t, len(events), 12)
	last := events[len(events)-1]
	require.Equal(t, 700.0, last.X)
	require.Equal(t, 500.0, last.Y)

	require.NoError(t, page.Mouse().Click(900, 454))
	hit, err := page.Evaluate(`() => +document.body.dataset.hit`)
	require.NoError(t, err)
	require.Equal(t, 1, hit)
}

func TestHumanMouseOffIsUpstream(t *testing.T) {
	BeforeEach(t)
	playwright.SetHumanMouse(false)
	defer playwright.SetHumanMouse(true)
	require.NoError(t, page.SetContent(humanMousePage))
	require.NoError(t, page.Mouse().Move(100, 100))
	_, err := page.Evaluate(recordPointerJS)
	require.NoError(t, err)

	require.NoError(t, page.Mouse().Move(700, 500))
	require.Len(t, pointerEvents(t), 1)
	require.NoError(t, page.Locator("#near").Click())
	moves := 0
	for _, e := range pointerEvents(t) {
		if e.Type == "mousemove" {
			moves++
		}
	}
	require.Equal(t, 2, moves)
}

func TestHumanMouseMissingElementKeepsBudget(t *testing.T) {
	BeforeEach(t)
	require.NoError(t, page.SetContent(humanMousePage))
	err := page.Locator("#nope").Click(playwright.LocatorClickOptions{Timeout: playwright.Float(600)})
	require.ErrorIs(t, err, playwright.ErrTimeout)
}
