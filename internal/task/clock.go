package task

import (
	"time"

	"golang.org/x/sys/unix"
)

// Clock is the clock on the wall. It can jump: somebody sets it, or the machine finds a time server. Tests let it jump.
var Clock = time.Now

// Now is time.time(), for what people and other programs read. What must happen after a while is measured with something else.
func Now() float64 { return float64(Clock().UnixNano()) / 1e9 }

// Passed is the seconds since the machine started, with those in which it slept. It never jumps and is the same for all processes; 0: not known.
func Passed() float64 {
	var t unix.Timespec
	if err := unix.ClockGettime(passed, &t); err != nil {
		return 0
	}
	return float64(t.Nano()) / 1e9
}

// EndIn sets the time limit.
func (c *Config) EndIn(seconds float64) {
	c.Deadline = Now() + seconds
	if now := Passed(); now > 0 {
		c.Until = now + seconds
	}
}

// Over says whether the time limit was reached, that many seconds ago.
func (c *Config) Over(ago float64) bool {
	if c.Until > 0 {
		return Passed() > c.Until+ago
	}
	return Now() > c.Deadline+ago
}

// Left is how many seconds there are until the time limit.
func (c *Config) Left() float64 {
	if c.Until > 0 {
		return c.Until - Passed()
	}
	return c.Deadline - Now()
}

// Since starts a watch that also counts the time in which the machine sleeps.
func Since() func() time.Duration {
	began, first := time.Now(), Passed()
	return func() time.Duration {
		if first > 0 {
			return time.Duration((Passed() - first) * float64(time.Second))
		}
		return time.Since(began)
	}
}
