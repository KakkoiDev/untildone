# Results of the swarms of 1 and 2 January 2027

`runs.jsonl` has one line for each of 300 runs in which a weak cloud model (Claude Haiku at low effort) stood in for Flint: case, verdict (`exit`), the hidden check (`passed`), turns, seconds.
275 were `SUCCESS` and right, 8 `UNPROVEN` and right, 12 `FAILED` and right, 5 `SUCCESS` and wrong (four of the library, one of the website builder). The causes and repairs are in
docs/EXPERIMENTS.md. `f*` are measurements of single rules, `n*` the judged nights with a queue.

The whole records of these runs (journals, every request and reply, 163 MB) and all 177 branches are not in the repository. They are on the owner's Mac in
`~/.local/share/untildone-bench/swarm-archive`: `results/`, and `swarm-branches.bundle`, from which each branch can be had back:
`git fetch ~/.local/share/untildone-bench/swarm-archive/swarm-branches.bundle refs/remotes/origin/swarm/NAME:NAME`
