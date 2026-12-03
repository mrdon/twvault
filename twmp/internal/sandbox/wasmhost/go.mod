// A separate module so the spike's wazero dependency stays out of
// twvault's go.mod until a sandbox design is chosen (docs/sandbox.md).
module github.com/mrdon/twvault/twmp/internal/sandbox/wasmhost

go 1.26.8

require github.com/tetratelabs/wazero v1.11.0

require golang.org/x/sys v0.38.0 // indirect
