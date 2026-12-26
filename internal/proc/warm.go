package proc

import (
	"runtime"
	"sync"
)

// Warm makes the threads this process will need, before there is no room for them. Go ends the whole program when the machine is full
// and it wants one more thread; a Python program just goes on. Threads are never given back, so once at the start is enough.
func Warm() {
	const threads = 16
	var ready, ended sync.WaitGroup
	ready.Add(threads)
	for range threads {
		ended.Go(func() {
			runtime.LockOSThread() // one of its own, for each at the same time
			defer runtime.UnlockOSThread()
			ready.Done()
			ready.Wait()
		})
	}
	ended.Wait()
}
