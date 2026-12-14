# perfqueue

The scripts behind the server measurements of 2026-12-12
(docs/perf/os-concepts-2026-12-12.md). They are kept so a run can be done
again the same way. The raw output of those runs is in
docs/perf/raw-2026-12-12/ and docs/perf/raw-2026-12-14/.

They were written for one machine: a Linux VM on a Mac. Read a script
before you run it.

## How it works

- `queue-runner.sh` runs job scripts one at a time, in name order, and
  writes each job's output to `results/`. It runs for as long as the file
  `queue/KEEP` exists. One job at a time keeps the numbers clean.
- `jobs/` holds the jobs that ran, in order. Each one is a few lines that
  call a helper below.
- `ab.sh` compares two or more settings on the same build, in turns, so
  the machine's mood does not favour one.
- `trialn.sh` and `trial-orig.sh` run one load trial.
- `abr.sh` and `trialr.sh` are the same two with the join rate taken
  from `RATE` (100 a second if unset), for overload by joining fast.
- Each trial gives the server a random `JWT_SECRET` of its own, so a
  copy of the source needs no `.env` (the 2026-12-14 runs failed at
  start-up without it).
- `run-cores.sh`, `run-thp.sh`, `knobs.sh`, `diag.sh` and `pg.sh` are the
  one-off runs: cores, huge pages, kernel settings, a diagnosis run, and
  a profile.

## Before a run

The scripts use two names that you must set:

- `S`: a work folder. It needs `queue/`, `queue-done/`, `results/`,
  `trials/` and `bin/`, and a copy of the source for each build a job
  names (`src-knobs`, `src-knobs2`, `src-all`).
- `REPO`: the path of this repo.

The saved copies had the real paths replaced by `$S` and `$REPO`. A path
inside single quotes will not expand; check each script you use.

## Rules

- Nothing else heavy may run on the machine during a job.
- Never point these at a server that real people use.
