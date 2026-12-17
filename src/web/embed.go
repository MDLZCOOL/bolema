// Package web embeds the single-file Vite production build.
package web

import _ "embed"

// Index contains the application served at /.
//
//go:embed dist/index.html
var Index []byte
