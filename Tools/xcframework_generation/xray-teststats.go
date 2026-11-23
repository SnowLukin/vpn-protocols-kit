package main

// TEST BUILD: memory composition of the Go side for device runs; not committed.

import "C"
import (
	"encoding/json"
	"runtime"
)

//export LibXrayRuntimeStats
func LibXrayRuntimeStats() *C.char {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	out, err := json.Marshal(map[string]uint64{
		"heap_alloc":    m.HeapAlloc,
		"heap_inuse":    m.HeapInuse,
		"heap_idle":     m.HeapIdle,
		"heap_released": m.HeapReleased,
		"stack_inuse":   m.StackInuse,
		"go_sys":        m.Sys,
		"goroutines":    uint64(runtime.NumGoroutine()),
		"num_gc":        uint64(m.NumGC),
	})
	if err != nil {
		return nil
	}
	return C.CString(string(out))
}
