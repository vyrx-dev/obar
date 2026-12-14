package mpris

import (
	"runtime"
	"testing"
	"time"
)

func TestCloseJoinsWatcher(t *testing.T) {
	startPrivateSessionBus(t)
	client := New()
	select {
	case <-client.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("client discovery did not finish")
	}
	done := make(chan struct{})
	go func() {
		client.Close()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not join the signal watcher")
	}
	client.Close()
}

func TestRepeatedCloseCyclesLeakNoWatchers(t *testing.T) {
	startPrivateSessionBus(t)
	before := runtime.NumGoroutine()
	const cycles = 20
	for i := 0; i < cycles; i++ {
		client := New()
		<-client.Ready()
		client.Close()
	}
	deadline := time.Now().Add(2 * time.Second)
	for runtime.NumGoroutine() > before+2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := runtime.NumGoroutine(); got > before+2 {
		t.Fatalf("goroutines = %d after %d cycles, want <= %d", got, cycles, before+2)
	}
}
