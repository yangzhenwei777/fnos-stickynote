//go:build !windows

package main

func acquireSingleInstance(_ string) (func(), bool) {
	return func() {}, true
}

func signalExistingInstance(_ string) {}

func startSingleInstanceWakeListener(_ string, _ func()) func() {
	return func() {}
}
