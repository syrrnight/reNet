// Package icon provides the reNet app icon in each platform's expected format.
package icon

import _ "embed"

//go:embed renet.png
var renetPNG []byte

//go:embed renet.ico
var renetICO []byte

// PNG returns the reNet icon used by Linux and macOS tray libraries.
func PNG(bool) []byte { return renetPNG }

// ICO returns the multi-size reNet icon used by Windows.
func ICO(bool) []byte { return renetICO }
