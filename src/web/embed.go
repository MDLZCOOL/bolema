// Package web embeds the single-file Vite production build.
package web

import (
	"bytes"
	_ "embed"
	"html"
)

// Version is set by the release build using the Git tag.
var Version = "dev"

//go:embed dist/index.html
var template []byte

// Index contains the application served at /.
var Index = bytes.Replace(template, []byte("__BOLEMA_VERSION__"), []byte(html.EscapeString(Version)), 1)
