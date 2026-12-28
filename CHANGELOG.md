# Changelog

All notable changes to cpsatgo are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- `Model.Name` gives a variable a name, which CP-SAT's errors about it then show.
- Printing a `Model` lists its variables, names and constraints.
- `Task.OnlyIf` makes a task happen only if every one of its conditions is 1, so
  a job can choose between machines.
- `Task.LengthVar` lets the solver decide how long a task takes.
- `Use` and `Model.AddCapacity`, which limit how much tasks use at once.
- `Box` and `Model.AddNoOverlap2D`, which keep boxes from overlapping.
- `Model.Maximize` makes a total as high as possible, without negating any
  numbers.
- `Options.Log` receives CP-SAT's own log, which helps to see why a solve is
  slow.
- `Model.SolveMany` returns the best few answers instead of one.

### Changed

- `Task` has new fields, so it can no longer be compared with `==`, and
  `Task{start, 3}` must be written with field names.

## [0.1.0] - 2026-12-27

### Added

- `OnlyIf` and `Unless` make a sum apply only if a choice is made, or only if it
  is not. `AddEqual`, `AddAtLeast` and `AddAtMost` now return a `Constraint`
  to call them on.
- `AddExactlyOne` requires exactly one of several choices.
- `Task` and `Model.AddNoOverlap`, which keep tasks from running at the same
  time.
- `Options.GapLimit` stops a solve once its answer is close enough to the best.
- `Result.Steps` reports how much work a solve took, so that several solves can
  share one `StepLimit`.

## [0.0.1] - 2026-12-27

First release.

### Added

- The `cpsat` package: build a model from whole-number variables, sums and
  at-most-one constraints, minimize a total, and solve it with CP-SAT from
  OR-Tools 9.15.
- Time and step limits, starting answers, and stopping through a
  `context.Context`, which keeps the best answer so far.
- Guides under `docs/` and four example programs.
