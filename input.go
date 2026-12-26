package playwright

import "sync"

type mouseImpl struct {
	channel *channel
	page    *pageImpl

	// mu serializes pointer travel; x, y is where the pointer was last sent.
	mu    sync.Mutex
	x, y  float64
	known bool
}

func newMouse(channel *channel) *mouseImpl {
	return &mouseImpl{
		channel: channel,
	}
}

// Move travels to the point like a hand does. With Steps set, or with the
// human pointer off, it is the upstream move.
func (m *mouseImpl) Move(x float64, y float64, options ...MouseMoveOptions) error {
	if HumanMouse() && (len(options) == 0 || options[0].Steps == nil) {
		return m.travel(x, y)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	_, err := m.channel.Send("mouseMove", map[string]any{
		"x": x,
		"y": y,
	}, options)
	if err == nil {
		m.x, m.y, m.known = x, y, true
	}
	return err
}

func (m *mouseImpl) Down(options ...MouseDownOptions) error {
	_, err := m.channel.Send("mouseDown", options)
	return err
}

func (m *mouseImpl) Up(options ...MouseUpOptions) error {
	_, err := m.channel.Send("mouseUp", options)
	return err
}

// Click travels to the point, rests there for a moment and holds the button
// as long as a finger does. With the human pointer off it is the upstream
// click.
func (m *mouseImpl) Click(x, y float64, options ...MouseClickOptions) error {
	if HumanMouse() {
		if err := m.travel(x, y); err != nil {
			return err
		}
		humanSettle()
		var option MouseClickOptions
		if len(options) == 1 {
			option = options[0]
		}
		if option.Delay == nil {
			option.Delay = humanPressDelay()
		}
		options = []MouseClickOptions{option}
	}
	_, err := m.channel.Send("mouseClick", map[string]any{
		"x": x,
		"y": y,
	}, options)
	if err == nil {
		m.mu.Lock()
		m.x, m.y, m.known = x, y, true
		m.mu.Unlock()
	}
	return err
}

func (m *mouseImpl) Dblclick(x, y float64, options ...MouseDblclickOptions) error {
	var option MouseDblclickOptions
	if len(options) == 1 {
		option = options[0]
	}
	return m.Click(x, y, MouseClickOptions{
		ClickCount: Int(2),
		Button:     option.Button,
		Delay:      option.Delay,
	})
}

func (m *mouseImpl) Wheel(deltaX, deltaY float64) error {
	_, err := m.channel.Send("mouseWheel", map[string]any{
		"deltaX": deltaX,
		"deltaY": deltaY,
	})
	return err
}

type keyboardImpl struct {
	channel *channel
}

func newKeyboard(channel *channel) *keyboardImpl {
	return &keyboardImpl{
		channel: channel,
	}
}

func (m *keyboardImpl) Down(key string) error {
	_, err := m.channel.Send("keyboardDown", map[string]any{
		"key": key,
	})
	return err
}

func (m *keyboardImpl) Up(key string) error {
	_, err := m.channel.Send("keyboardUp", map[string]any{
		"key": key,
	})
	return err
}

func (m *keyboardImpl) InsertText(text string) error {
	_, err := m.channel.Send("keyboardInsertText", map[string]any{
		"text": text,
	})
	return err
}

func (m *keyboardImpl) Type(text string, options ...KeyboardTypeOptions) error {
	_, err := m.channel.Send("keyboardType", map[string]any{
		"text": text,
	}, options)
	return err
}

func (m *keyboardImpl) Press(key string, options ...KeyboardPressOptions) error {
	_, err := m.channel.Send("keyboardPress", map[string]any{
		"key": key,
	}, options)
	return err
}

type touchscreenImpl struct {
	channel *channel
}

func newTouchscreen(channel *channel) *touchscreenImpl {
	return &touchscreenImpl{
		channel: channel,
	}
}

func (t *touchscreenImpl) Tap(x int, y int) error {
	_, err := t.channel.Send("touchscreenTap", map[string]any{"x": x, "y": y})
	return err
}
