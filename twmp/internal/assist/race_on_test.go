//go:build race

package assist_test

// raceSlowdown stretches the harness's waits: the race detector runs
// scripts several times slower, and a 2M-step budget alone took ~4.5s.
const raceSlowdown = 10
