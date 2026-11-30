// Package web holds the browser front end of tw (see cmd/twweb and
// cmd/twweb-wasm). static/ is served as-is; "make web-build" adds the
// generated tw.wasm and wasm_exec.js (and their .gz/.br forms) to it
// before cmd/twweb is built, so they are embedded too.
package web

import "embed"

// Static is the site's files, rooted at "static".
//
//go:embed all:static
var Static embed.FS
