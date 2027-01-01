# Changelog

All notable changes to cpsatgo are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Six runnable API examples for scheduling, packing, conditional constraints and
  finding the best few answers.

### Changed

- An error about a mistake in a model says which line of your program made it, such
  as `(main.go:24)`, and gives the variable's name and limits where that helps.
  Limits that are too wide, and numbers that could overflow, are still reported in
  CP-SAT's words and without a line.
- A `Var` that was never set is now called that, and not a variable from another
  model.

### Fixed

- A schedule or packing with very large times, such as nanoseconds since 1970, could
  end the whole program or be `Infeasible` when there was an answer. It happened with
  `LinearizationLevel: 2` and with several `Workers`. CP-SAT's cuts overflow there,
  so cpsatgo now turns them off for such models.

## [0.2.1] - 2026-12-28

### Added

- An example that plans who is on call, also at the top of the README.
- The installation guide shows how to run a program in a container.

### Fixed

- `AddNoOverlap2D` could say `Infeasible` when there was an answer, or call an
  answer `Optimal` when there was a better one. This is a mistake in CP-SAT 9.15
  when some boxes have conditions and some have a `LengthVar`. Such models can now
  take longer to solve.

## [0.2.0] - 2026-12-28

### Added

- `Model.Name` gives a variable a name, which CP-SAT's errors about it then show.
- Printing a `Model` lists its variables, names and constraints.
- `Task.OnlyIf` makes a task happen only if every one of its conditions is 1, so
  a job can choose between machines.
- `Task.LengthVar` lets the solver decide how long a task takes.
- `Use` and `Model.AddCapacity`, which limit how much tasks use at once.
- `Box` and `Model.AddNoOverlap2D`, which keep boxes from overlapping.
- `AddAllDifferent` gives every variable a different value.
- `AddAllowed` and `AddForbidden` take a list of combinations that are the only
  ones allowed, or that are ruled out.
- `AddIntFrom` adds a variable that skips values, such as 0 or from 20 to 40.
- `AddLargest` and `AddSmallest` set a variable to the largest or smallest of
  others.
- `AddProduct` multiplies variables.
- `AddQuotient` and `AddRemainder` divide one variable by another, with the same
  rounding as Go.
- `AddLookup` picks a value from a list by its position.
- `AddOdd` requires an odd number of choices.
- `Model.Maximize` makes a total as high as possible, without negating any
  numbers.
- `Options.Log` receives CP-SAT's own log, which helps to see why a solve is
  slow.
- `Model.SolveMany` returns the best few answers instead of one.

### Changed

- `Task` has new fields, so it can no longer be compared with `==` or used as a
  map key, and `Task{start, 3}` must be written with field names. `Options` has a
  new field too, so it also needs field names.

### Fixed

- When CP-SAT rejects a model without saying why, `InvalidModelError` now says so
  instead of ending after the colon.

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
