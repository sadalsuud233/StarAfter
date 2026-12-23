// Package starafter embeds the release version in the CLI and release tool.
package starafter

import (
	_ "embed"
	"strings"
)

//go:generate go run ./tools/release -sync

//go:embed VERSION
var rawVersion string

func Version() string { return strings.TrimSpace(rawVersion) }
