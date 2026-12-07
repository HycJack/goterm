package view

import (
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/akazwz/vtcore"
	"github.com/nsgo-dev/nsgo/core"
)

// sinkRefOrProps is the ref the sink binds: the shell's, when it gave
// one, else the view's own.
func (v *view) sinkRefOrProps() *core.Ref {
	if v.p.Ref != nil {
		return v.p.Ref
	}
	return v.sinkRef
}

// sent is how much typing the sink has on the wire: what differs from it
// goes as backspaces and text, as autocorrection and input methods
// rewrite what an input holds.
func (v *view) sinkView() core.Node {
	clear := core.RGBA(0xffffff, 0)
	return core.Input{
		Ref:            v.sinkRefOrProps(),
		Label:          v.p.Label,
		AutoFocus:      v.p.AutoFocus,
		Value:          v.sink.Get,
		HideCaret:      true,
		NoAutoCorrect:  true,
		AutoCapitalize: core.AutoCapitalizeNone,
		PasteBehavior:  core.PasteReport,
		OnPaste: func(p core.PasteEvent) {
			if p.Text != "" && v.session() != nil {
				_ = v.session().Paste(p.Text, false)
			}
		},
		OnChange: v.sinkChanged,
		// A software keyboard's Return and Backspace reach no key binding:
		// Return submits, keeping the keyboard, and Backspace in an empty
		// sink changes nothing.
		SubmitBehavior: core.SubmitBehaviorSubmit,
		OnSubmit: func(string) {
			v.sent = ""
			v.sink.Set("")
			v.key("enter")
		},
		OnKeyPress: func(key string) {
			if key == "Backspace" && v.sink.GetUntracked() == "" {
				v.key("backspace")
			}
		},
		OnCompositionChange: func(c core.Composition) {
			if c.Composing {
				v.composing.Set(c.Text)
				return
			}
			v.composing.Set("")
			v.flushSink()
		},
		OnFocus: func() {
			v.focused.Set(true)
			if s := v.session(); s != nil {
				s.Focus(true)
			}
			if v.p.OnFocus != nil {
				v.p.OnFocus()
			}
		},
		OnBlur: func() {
			v.focused.Set(false)
			if s := v.session(); s != nil {
				s.Focus(false)
			}
			if v.p.OnBlur != nil {
				v.p.OnBlur()
			}
		},
		StyleFunc: func() core.Style {
			c := v.caret.Get()
			return core.Style{Position: core.Absolute, Left: core.Pt(c.X), Top: core.Pt(c.Y),
				Width: core.Pt(1), Height: core.Pt(core.Points(v.cellH)), Color: clear, Background: clear,
				SelectionColor: clear, FontSize: v.font(false, false).Size, Padding: core.Edges{}, BorderWidth: 0}
		},
	}
}

// sinkChanged takes what the sink holds now. Platforms report the text an
// input method commits before the composition's end, which sends it.
func (v *view) sinkChanged(text string) {
	v.sink.Set(text)
	if v.composing.GetUntracked() == "" {
		v.flushSink()
	}
}

// flushSink sends how the sink differs from what was sent, as
// backspaces and typed text.
func (v *view) flushSink() {
	text, held := v.sink.GetUntracked(), v.sent
	common := 0
	for common < len(held) && common < len(text) && held[common] == text[common] {
		common++
	}
	for common > 0 && common < len(held) && !utf8.RuneStart(held[common]) {
		common--
	}
	for range utf8.RuneCountInString(held[common:]) {
		v.key("backspace")
	}
	v.typed(text[common:])
	v.sent = text
	if len(text) > 256 {
		v.sent = ""
		v.sink.Set("")
	}
}

// typed sends text typed or committed by an input method: a character
// as its key, for programs that ask for keys, and more as text.
func (v *view) typed(text string) {
	if text == "" || v.session() == nil {
		return
	}
	r, size := utf8.DecodeRuneInString(text)
	if size == len(text) {
		if k, unshifted, shift := keyOfRune(r); k != vtcore.KeyUnidentified {
			var mods vtcore.Mods
			if shift {
				mods = vtcore.Shift
			}
			v.sendKey(vtcore.KeyEvent{Key: k, Mods: mods, ConsumedMods: mods, UTF8: text, UnshiftedCodepoint: unshifted})
			return
		}
	}
	s := v.session()
	s.With(func(t *vtcore.Terminal, _ *vtcore.RenderState) {
		t.ScrollBottom()
		t.ClearSelection()
	})
	s.Write([]byte(text))
	v.bumpPosted()
}

// key sends a bound key, as core names it.
func (v *view) key(name string) {
	k, r, mods := parseKey(name)
	var text string
	if r >= ' ' {
		text = string(r)
		if mods&vtcore.Shift != 0 {
			text = strings.ToUpper(text)
		}
	}
	v.sendKey(vtcore.KeyEvent{Key: k, Mods: mods, UTF8: text, UnshiftedCodepoint: uint32(r)})
}

// sendKey sends an encoded key and redraws.
func (v *view) sendKey(e vtcore.KeyEvent) {
	if v.session() == nil {
		return
	}
	v.session().Key(e)
	v.bumpPosted()
}

// runeKeys is the physical key of each ASCII character, built from the
// table of named keys and the letters and digits. init fills it, after
// keyTable has all its keys.
var runeKeys = map[rune]vtcore.Key{}

// keyOfRune is the physical key of a character, and whether shift
// makes it.
func keyOfRune(r rune) (vtcore.Key, uint32, bool) {
	lower := unicode.ToLower(r)
	shift := lower != r
	if lower < 0x80 {
		if k, ok := runeKeys[lower]; ok {
			return k, uint32(lower), shift
		}
	}
	return vtcore.KeyUnidentified, 0, shift
}

// keySent holds the key, and the character it types without modifiers.
type keySent struct {
	key vtcore.Key
	r   rune
}

// keyTable maps the keys core names to vtcore's.
var keyTable = map[string]keySent{
	"enter": {vtcore.KeyEnter, '\r'}, "escape": {vtcore.KeyEscape, 0}, "backspace": {vtcore.KeyBackspace, 0},
	"tab": {vtcore.KeyTab, '\t'}, "space": {vtcore.KeySpace, ' '}, "delete": {vtcore.KeyDelete, 0},
	"home": {vtcore.KeyHome, 0}, "end": {vtcore.KeyEnd, 0}, "pageup": {vtcore.KeyPageUp, 0}, "pagedown": {vtcore.KeyPageDown, 0},
	"left": {vtcore.KeyArrowLeft, 0}, "right": {vtcore.KeyArrowRight, 0}, "up": {vtcore.KeyArrowUp, 0}, "down": {vtcore.KeyArrowDown, 0},
	"-": {vtcore.KeyMinus, '-'}, "=": {vtcore.KeyEqual, '='}, ",": {vtcore.KeyComma, ','}, ".": {vtcore.KeyPeriod, '.'},
	"/": {vtcore.KeySlash, '/'}, ";": {vtcore.KeySemicolon, ';'}, "'": {vtcore.KeyQuote, '\''}, "[": {vtcore.KeyBracketLeft, '['},
	"]": {vtcore.KeyBracketRight, ']'}, "\\": {vtcore.KeyBackslash, '\\'}, "`": {vtcore.KeyBackquote, '`'},
}

func init() {
	for i := 1; i <= 12; i++ {
		keyTable[fName(i)] = keySent{vtcore.KeyF1 + vtcore.Key(i-1), 0}
	}
	for i := range 10 {
		keyTable[string(rune('0'+i))] = keySent{vtcore.KeyDigit0 + vtcore.Key(i), '0' + rune(i)}
	}
	for i := range 26 {
		keyTable[string(rune('a'+i))] = keySent{vtcore.KeyA + vtcore.Key(i), 'a' + rune(i)}
	}
	for _, e := range keyTable {
		if e.r > 0 {
			runeKeys[e.r] = e.key
		}
	}
}

func fName(i int) string {
	if i < 10 {
		return "f" + string(rune('0'+i))
	}
	return "f" + string(rune('0'+i/10)) + string(rune('0'+i%10))
}

// namedKeys are the keys that type no text, or text the sink must not
// take, which the view binds.
var namedKeys = []string{
	"enter", "escape", "backspace", "tab", "delete", "home", "end", "pageup", "pagedown",
	"left", "right", "up", "down",
	"f1", "f2", "f3", "f4", "f5", "f6", "f7", "f8", "f9", "f10", "f11", "f12",
}

// textKeys are the keys that type a character, which the view binds with
// Control, or Alt where Alt types no character.
var textKeys = func() []string {
	k := []string{"space", "-", "=", ",", ".", "/", ";", "'", "[", "]", "\\", "`"}
	for i := range 10 {
		k = append(k, string(rune('0'+i)))
	}
	for i := range 26 {
		k = append(k, string(rune('a'+i)))
	}
	return k
}()

// parseKey reads a key core names ("ctrl+shift+left") as vtcore's key,
// the character it types without modifiers, and the modifiers.
func parseKey(name string) (vtcore.Key, rune, vtcore.Mods) {
	parts := strings.Split(name, "+")
	var mods vtcore.Mods
	for _, m := range parts[:len(parts)-1] {
		switch m {
		case "shift":
			mods |= vtcore.Shift
		case "ctrl":
			mods |= vtcore.Ctrl
		case "alt":
			mods |= vtcore.Alt
		case "meta":
			mods |= vtcore.Super
		}
	}
	name = parts[len(parts)-1]
	if e, ok := keyTable[name]; ok {
		return e.key, e.r, mods
	}
	if len([]rune(name)) == 1 {
		return vtcore.KeyUnidentified, []rune(name)[0], mods
	}
	return vtcore.KeyUnidentified, 0, mods
}

// bindKeys binds the keys the sink must not take while the view has the
// focus: those typing no text, Control's and, where Option types no
// characters, Alt's; and copy and paste.
func (v *view) bindKeys(cx *core.Scope) {
	apple := runtime.GOOS == "darwin" || runtime.GOOS == "ios"
	bind := func(name string, fn func()) {
		cx.OnKeyWith(name, core.KeyOptions{When: core.KeyAlways, Repeat: true}, fn)
	}
	sendKey := func(name string) { bind(name, func() { v.key(name) }) }
	for _, k := range namedKeys {
		for m := range 8 {
			name := k
			if m&4 != 0 {
				name = "alt+" + name
			}
			if m&2 != 0 {
				name = "ctrl+" + name
			}
			if m&1 != 0 {
				name = "shift+" + name
			}
			sendKey(name)
		}
	}
	for _, k := range textKeys {
		sendKey("ctrl+" + k)
		sendKey("ctrl+shift+" + k)
		if !apple {
			sendKey("alt+" + k)
			sendKey("alt+shift+" + k)
		}
	}
	scroll := func(name string, rows func() int) {
		bind(name, func() {
			s := v.session()
			if s == nil {
				return
			}
			s.With(func(t *vtcore.Terminal, _ *vtcore.RenderState) {
				if !t.AltScreen() {
					t.Scroll(rows())
				}
			})
			v.bumpPosted()
		})
	}
	scroll("shift+pageup", func() int { return -v.rows })
	scroll("shift+pagedown", func() int { return v.rows })
	if apple {
		bind("meta+c", v.copy)
		bind("meta+a", v.selectAll)
		return
	}
	bind("ctrl+shift+c", v.copy)
	bind("ctrl+shift+a", v.selectAll)
	bind("ctrl+shift+v", v.paste)
}
