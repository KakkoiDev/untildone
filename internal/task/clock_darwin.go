package task

import "golang.org/x/sys/unix"

const passed = unix.CLOCK_MONOTONIC // goes on while the machine sleeps, unlike the one of Linux
