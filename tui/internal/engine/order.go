package engine

import "cmp"

// Line are the waiting ones of these tasks in the order in which they run (SPEC.md, section 4). The tasks come as they stand in the file:
// of each folder, the one that stands first there runs first.
func Line(tasks []Task) []Task {
	folders := map[string][]Task{}
	heads := []string{} // the folders with a task that waits
	for _, t := range tasks {
		if t.Status != Waiting {
			continue
		}
		if len(folders[t.Dir]) == 0 {
			heads = append(heads, t.Dir)
		}
		folders[t.Dir] = append(folders[t.Dir], t)
	}
	next := make([]Task, len(heads)) // the first of each folder
	for i, dir := range heads {
		next[i] = folders[dir][0]
	}
	line := []Task{}
	for len(next) > 0 {
		best := 0
		for i := range next {
			if sooner(&next[i], &next[best]) < 0 {
				best = i
			}
		}
		t := next[best]
		line = append(line, t)
		if rest := folders[t.Dir][1:]; len(rest) > 0 {
			folders[t.Dir], next[best] = rest, rest[0]
			continue
		}
		next[best] = next[len(next)-1]
		next = next[:len(next)-1]
	}
	return line
}

func sooner(x, y *Task) int {
	late := func(t *Task) int {
		if t.First {
			return 0
		}
		return 1
	}
	return cmp.Or(cmp.Compare(x.Place, y.Place), cmp.Compare(x.Rounds, y.Rounds), cmp.Compare(late(x), late(y)), cmp.Compare(x.ID, y.ID))
}

// Orphan is a task that works on although its queue is not there any more: it was killed. It means something only when no queue runs.
func (t Task) Orphan() bool { return t.Status == Running && t.Project.Alive }
