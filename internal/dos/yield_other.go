//go:build !js

package dos

// yieldTick is only needed in WebAssembly (see yield_js.go).
func (m *Machine) yieldTick() {}

func machineStarted() {}
func machineDone()    {}
