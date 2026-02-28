// Copyright (c) 2026 BVK Chaitanya

//go:build ignore

package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/bvkgo/x11kbmap"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/render"
	"github.com/jezek/xgb/xproto"
)

func main() {
	conn := must1(xgb.NewConn())
	defer conn.Close()

	must(render.Init(conn))

	setup := xproto.Setup(conn)
	screen := setup.DefaultScreen(conn)

	width, height := uint16(100), uint16(100)

	// Create a window.
	cmid := must1(xproto.NewColormapId(conn))
	check(xproto.CreateColormapChecked(conn, xproto.ColormapAllocNone, cmid, screen.Root, screen.RootVisual))

	window := must1(xproto.NewWindowId(conn))
	check(xproto.CreateWindowChecked(conn, screen.RootDepth, window, screen.Root,
		200 /* x */, 100 /* y */, width, height, 0,
		xproto.WindowClassInputOutput,
		screen.RootVisual,
		xproto.CwBackPixel|xproto.CwBorderPixel|xproto.CwEventMask|xproto.CwColormap,
		[]uint32{0xffffffff, 0,
			xproto.EventMaskKeyPress | xproto.EventMaskKeyRelease,
			uint32(cmid)}))
	defer xproto.DestroyWindow(conn, window)

	// Map the window.
	check(xproto.MapWindowChecked(conn, window))

	// Configure a timeout.
	ctx, cancel := context.WithTimeout(context.TODO(), 60*time.Second)
	defer cancel()

	stopf := context.AfterFunc(ctx, func() {
		conn.Close()
	})
	defer stopf()

	fmt.Println("Press Control-Shift-Q to quit (or wait for 60 seconds)")

	kbmap := must1(x11kbmap.New(conn))

	for ctx.Err() == nil {
		ev, xerr := conn.WaitForEvent()
		if xerr != nil {
			log.Printf("Error: %s\n", xerr)
			return
		}
		if ev == nil {
			return
		}

		switch xev := ev.(type) {
		case xproto.DestroyNotifyEvent:
			return

		case xproto.KeyPressEvent:
			key := kbmap.Lookup(xev.Detail, xev.State)
			fmt.Printf("KeyPressEvent[%q]: %#v\n", key, key)
			if key.Rune == 'Q' && key.Modifiers&xproto.ModMaskControl != 0 {
				return
			}

		case xproto.KeyReleaseEvent:
			key := kbmap.Lookup(xev.Detail, xev.State)
			fmt.Printf("KeyPressEvent[%q]: %#v\n", key, key)

		case xproto.MappingNotifyEvent:
			if xev.Request == xproto.MappingModifier || xev.Request == xproto.MappingKeyboard {
				newMap, err := x11kbmap.New(conn)
				if err != nil {
					log.Fatalf("could not prepare keysym table: %v", err)
				}
				kbmap = newMap
			}
		}
	}
}

func check[T interface{ Check() error }](x T) {
	if err := x.Check(); err != nil {
		log.Panic(err)
	}
}

func must(err error) {
	if err != nil {
		log.Panic(err)
	}
}

func must1[T any](v T, err error) T {
	if err != nil {
		log.Panic(err)
	}
	return v
}

func must2[T1, T2 any](a T1, b T2, err error) (T1, T2) {
	if err != nil {
		log.Panic(err)
	}
	return a, b
}
