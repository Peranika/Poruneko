package main

import (
	"log"
	"net/http"
	_ "net/http/pprof" // registers /debug/pprof on the default mux
	"os"
)

// startProfiler serves Go's profiles (memory, goroutines...) at PORUNEKO_PPROF (such as 127.0.0.1:6060), for finding
// what takes memory or time in a running app. Off unless that is set
func startProfiler() {
	addr := os.Getenv("PORUNEKO_PPROF")
	if addr == "" {
		return
	}
	go func() {
		log.Printf("[pprof] listening on %s", addr)
		if err := http.ListenAndServe(addr, nil); err != nil {
			log.Printf("[pprof] %v", err)
		}
	}()
}
