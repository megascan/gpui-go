//go:build !linux

package main

func exampleMain() {
	panic("This example requires Linux with a Wayland compositor that supports layer-shell.")
}
