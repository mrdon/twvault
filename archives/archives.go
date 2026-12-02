//go:build !js

// Package archives embeds the original game distribution archives so tw
// can install any supported version offline with no download step. (The
// browser build fetches them on demand instead; see fetch_js.go.)
package archives

import "embed"

// FS holds the archives, e.g. "tw2002/2002103D.ZIP".
//
//go:embed helpers tw2002 twgs220b tw2001 tw2-sherrick galactic-warzone galactic-empire star-trader-1000 yankee-trader ultimate-universe
//go:embed tw2/SOURCE/TW2.COM tw2/SOURCE/TW2.00? tw2/SOURCE/*.DAT tw2/SOURCE/*.DOC tw2/SOURCE/*.MSG tw2/SOURCE/TWEDIT.COM tw2/SOURCE/TEDIT.COM
var FS embed.FS
