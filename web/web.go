// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web embeds the Holdtemp progressive web app.
package web

import "embed"

// FS holds the app's files under static/.
//
//go:embed static
var FS embed.FS
