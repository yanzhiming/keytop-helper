//go:build android

// Package mobile exposes only the local server bootstrap to Android's WebView.
package mobile

import "cnb.cool/yanzhiming/keytop-helper/internal/app"

func Start(root, timezone string) (string, error) { return app.StartMobile(root, timezone) }
