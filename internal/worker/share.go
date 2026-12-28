package worker

// ShareOf is the rule time-share: the limit in seconds of one command or check in a run of so many seconds. A repair of a 40B model,
// `let n = n - v` in a loop, never ended, and the one check that ran it took 300 of the 612 seconds of the run. Now it is a twentieth
// of the run, but not less than 30 seconds, since a right program may be slow to build; and never more than the limit was.
func ShareOf(run, limit float64) float64 {
	if ruleOff("time-share") {
		return limit
	}
	return min(limit, max(30, run/20))
}
