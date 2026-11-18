package frontend

import "embed"

// Only public assets are embedded. Never embed config.json, settings.json or data/.
//
//go:embed dist shared/plate-types.json
var Files embed.FS
