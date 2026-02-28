// Copyright 2015 The Go Authors. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package x11kbmap

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/bvkgo/x11keysym"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// ASCII mapping for Numeric Pad keysyms. TODO: What about others, like
// XK_KP_Space, XK_KP_Enter, etc?
var keypadRuneMap = map[xproto.Keysym]rune{
	x11keysym.XK_KP_Equal:    '=',
	x11keysym.XK_KP_Multiply: '*',
	x11keysym.XK_KP_Add:      '+',
	x11keysym.XK_KP_Subtract: '-',
	x11keysym.XK_KP_Decimal:  '.',
	x11keysym.XK_KP_Divide:   '/',
	x11keysym.XK_KP_0:        '0',
	x11keysym.XK_KP_1:        '1',
	x11keysym.XK_KP_2:        '2',
	x11keysym.XK_KP_3:        '3',
	x11keysym.XK_KP_4:        '4',
	x11keysym.XK_KP_5:        '5',
	x11keysym.XK_KP_6:        '6',
	x11keysym.XK_KP_7:        '7',
	x11keysym.XK_KP_8:        '8',
	x11keysym.XK_KP_9:        '9',
}

type Key struct {
	Modifiers uint16
	Keysym    xproto.Keysym
	Rune      rune
}

type KeyboardMapping struct {
	Table [256][6]xproto.Keysym

	NumLockMod, ModeSwitchMod, ISOLevel3ShiftMod uint16
}

// Lookup finds the key represented by 'detail' and 'state' members of an X11
// keyboard event. Returns the X11 key symbol and an unicode codepoint for the
// key.
//
// Returns utf8.RuneError as the rune if key doesn't have a valid unicode codepoint.
func (km *KeyboardMapping) Lookup(detail xproto.Keycode, state uint16) Key {
	te := km.Table[uint8(detail)][0:2]
	if state&km.ModeSwitchMod != 0 {
		te = km.Table[uint8(detail)][2:4]
	}
	if state&km.ISOLevel3ShiftMod != 0 {
		te = km.Table[uint8(detail)][4:6]
	}

	// The key event's rune depends on whether the shift key is down.
	unshifted, shifted := xproto.Keysym(te[0]), xproto.Keysym(te[1])

	sym := unshifted
	if state&km.NumLockMod != 0 && isKeypad(shifted) {
		if state&xproto.ModMaskShift == 0 {
			sym = shifted
		}
	} else if state&xproto.ModMaskShift != 0 {
		sym = unshifted
		// In X11, a zero keysym when shift is down means to use what the
		// keysym is when shift is up.
		if sym == 0 {
			sym = unshifted
		}
	}

	if 0 <= sym && sym < utf8.RuneSelf {
		r := rune(sym)
		if state&xproto.ModMaskLock != 0 {
			r = unicode.ToUpper(r)
		}
		return Key{Modifiers: cleanModMask(state), Keysym: sym, Rune: r}
	}

	if r, ok := keypadRuneMap[sym]; ok {
		return Key{Modifiers: cleanModMask(state), Keysym: sym, Rune: r}
	}

	if r, ok := x11keysym.Keysym2CodepointMap[sym]; ok {
		if state&xproto.ModMaskLock != 0 {
			r = unicode.ToUpper(r)
		}
		return Key{Modifiers: cleanModMask(state), Keysym: sym, Rune: r}
	}

	return Key{Modifiers: cleanModMask(state), Keysym: sym, Rune: utf8.RuneError}
}

func (km *KeyboardMapping) LookupRune(r rune) (xproto.Keycode, uint16) {
	for i, item := range km.Table {
		for j, ksym := range item {
			if ksym == xproto.Keysym(r) {
				if j == 0 {
					return xproto.Keycode(i), 0
				}
				if j == 1 {
					return xproto.Keycode(i), xproto.ModMaskShift
				}
			}
			if unicode.IsUpper(r) && ksym == xproto.Keysym(unicode.ToLower(r)) {
				return xproto.Keycode(i), xproto.ModMaskShift
			}
		}
	}
	return 0, 0
}

func isKeypad(keysym xproto.Keysym) bool {
	return keysym >= x11keysym.XK_KP_Space && keysym <= x11keysym.XK_KP_Equal
}

// New constructs a keyboard mapping instance for the X11 server.
func New(conn *xgb.Conn) (*KeyboardMapping, error) {
	km := new(KeyboardMapping)

	const keyLo, keyHi = 8, 255
	kmap, err := xproto.GetKeyboardMapping(conn, keyLo, keyHi-keyLo+1).Reply()
	if err != nil {
		return nil, err
	}
	n := int(kmap.KeysymsPerKeycode)
	if n < 2 {
		return nil, fmt.Errorf("x11keys: too few keysyms per keycode: %d", n)
	}
	for i := keyLo; i <= keyHi; i++ {
		for j := 0; j < 6; j++ {
			if j < n {
				km.Table[i][j] = kmap.Keysyms[(i-keyLo)*n+j]
			} else {
				km.Table[i][j] = 0
			}
		}
	}

	// Figure out which modifier is the numlock modifier (see chapter 12.7 of the XLib Manual).
	mmap, err := xproto.GetModifierMapping(conn).Reply()
	if err != nil {
		return nil, err
	}
	km.NumLockMod, km.ModeSwitchMod, km.ISOLevel3ShiftMod = 0, 0, 0
	numLockFound, modeSwitchFound, isoLevel3ShiftFound := false, false, false

modifierSearchLoop:
	for modifier := 0; modifier < 8; modifier++ {
		for i := 0; i < int(mmap.KeycodesPerModifier); i++ {
			switch km.Table[mmap.Keycodes[modifier*int(mmap.KeycodesPerModifier)+i]][0] {
			case x11keysym.XK_Num_Lock:
				km.NumLockMod = 1 << uint(modifier)
				numLockFound = true
			case x11keysym.XK_Mode_switch:
				km.ModeSwitchMod = 1 << uint(modifier)
				modeSwitchFound = true
			case x11keysym.XK_ISO_Level3_Shift:
				km.ISOLevel3ShiftMod = 1 << uint(modifier)
				isoLevel3ShiftFound = true
			}
			if numLockFound && modeSwitchFound && isoLevel3ShiftFound {
				break modifierSearchLoop
			}
		}
	}
	return km, nil
}

func (k Key) String() string {
	var sb strings.Builder
	if k.Modifiers&xproto.ModMaskControl != 0 {
		sb.WriteString("Control-")
	}
	if k.Modifiers&xproto.ModMaskShift != 0 {
		sb.WriteString("Shift-")
	}
	if k.Modifiers&xproto.ModMask1 != 0 {
		sb.WriteString("Mod1-")
	}
	if k.Modifiers&xproto.ModMask2 != 0 {
		sb.WriteString("Mod2-")
	}
	if k.Modifiers&xproto.ModMask3 != 0 {
		sb.WriteString("Mod3-")
	}
	if k.Modifiers&xproto.ModMask4 != 0 {
		sb.WriteString("Mod4-")
	}
	if k.Modifiers&xproto.ModMask5 != 0 {
		sb.WriteString("Mod5-")
	}
	sb.WriteString(strings.TrimPrefix(x11keysym.Keysym2StringMap[k.Keysym], "XK_"))
	return sb.String()
}

func cleanModMask(state uint16) uint16 {
	return state & (xproto.ModMaskControl | xproto.ModMaskShift |
		xproto.ModMask1 | xproto.ModMask2 | xproto.ModMask3 | xproto.ModMask4 | xproto.ModMask5)
}
