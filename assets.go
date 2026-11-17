package main

import "embed"

// Only public assets are embedded. Never embed config.json, settings.json or data/.
//
//go:embed web shared/plate-types.json
var assets embed.FS
