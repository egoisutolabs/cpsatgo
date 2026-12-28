# cpsatgo

[![Go Reference](https://pkg.go.dev/badge/github.com/egoisutolabs/cpsatgo/cpsat.svg)](https://pkg.go.dev/github.com/egoisutolabs/cpsatgo/cpsat)
[![CI](https://github.com/egoisutolabs/cpsatgo/actions/workflows/ci.yml/badge.svg)](https://github.com/egoisutolabs/cpsatgo/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/egoisutolabs/cpsatgo)](https://goreportcard.com/report/github.com/egoisutolabs/cpsatgo)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Schedules, rosters, assignments and packing in Go. You write down the rules and
what a good answer is, and cpsatgo finds the best answer and proves it.

It is a small package for CP-SAT, the constraint programming solver in Google's
[OR-Tools](https://github.com/google/or-tools). It works with `go get` and needs
no Bazel.

## Example

Three people share six days on call. Everyone takes two days, nobody takes two
in a row, and some days suit some people better than others:

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/egoisutolabs/cpsatgo/cpsat"
)

func main() {
	people := []string{"Ana", "Ben", "Chloe"}
	days := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	dislikes := [][]int64{ // how much each person would mind each day
		{3, 2, 3, 0, 9, 9},
		{2, 1, 0, 3, 4, 0},
		{0, 2, 2, 2, 3, 3},
	}

	model := cpsat.NewModel()
	onCall := make([][]cpsat.Var, len(people)) // 1 if this person has this day
	var total []cpsat.Term
	for p := range people {
		var count []cpsat.Term
		for d := range days {
			onCall[p] = append(onCall[p], model.AddBool())
			count = append(count, onCall[p][d].Times(1))
			total = append(total, onCall[p][d].Times(dislikes[p][d]))
			if d > 0 {
				model.AddAtMostOne(onCall[p][d-1], onCall[p][d]) // no two days in a row
			}
		}
		model.AddEqual(count, 2) // two days each
	}
	for d := range days {
		model.AddExactlyOne(onCall[0][d], onCall[1][d], onCall[2][d]) // one person a day
	}
	model.Minimize(total)

	result, err := model.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Status(), result.Total())
	for d, day := range days {
		for p, person := range people {
			if yes, _ := result.Value(onCall[p][d]); yes == 1 {
				fmt.Println(day, person)
			}
		}
	}
}
```

```text
Optimal 5
Mon Chloe
Tue Ana
Wed Ben
Thu Ana
Fri Chloe
Sat Ben
```

`Optimal` means that no other rota is better. Giving each day in turn to whoever
minds it least comes to 16. This program is in
[`examples/on_call`](examples/on_call).

## Installation

cpsatgo links against an installed OR-Tools 9.15 through cgo. Nothing is
bundled.

```bash
# macOS
brew install or-tools

go get github.com/egoisutolabs/cpsatgo/cpsat
```

Go 1.25 or newer and a C compiler are required. Linux, other locations and
build errors are covered in the [installation guide](docs/installation.md).

## Features

- **Fits a Go service.** Solves stop on a `context.Context`, several can run at
  once, and Ctrl-C reaches your program.
- **Safe.** A mistake in a model is an error from `Solve`, with the reason. That
  includes a variable used in the wrong model.
- **Repeatable.** The defaults give the same answer every time.
- **Tested.** Random models are compared with a search through every answer, on
  macOS and Linux.

| To model | Use |
| --- | --- |
| Limits on a sum, also only if a choice is made | `AddAtMost`, `AddAtLeast`, `AddEqual`, `OnlyIf`, `Unless` |
| Choices | `AddAtMostOne`, `AddExactlyOne`, `AddOdd` |
| Schedules, with optional and flexible tasks | `AddNoOverlap`, `AddCapacity` |
| Packing | `AddNoOverlap2D` |
| Different values, and listed combinations | `AddAllDifferent`, `AddAllowed`, `AddForbidden` |
| Arithmetic between variables | `AddProduct`, `AddQuotient`, `AddRemainder`, `AddLargest`, `AddSmallest`, `AddLookup` |

`Minimize` or `Maximize` says what the best answer is, and `SolveMany` returns
the best few. The [modeling guide](docs/modeling.md) explains each of them.

## Documentation

| Guide | Covers |
| --- | --- |
| [Installation](docs/installation.md) | macOS, Linux, custom locations, build errors |
| [Modeling](docs/modeling.md) | Variables, constraints, the total, starting answers |
| [Solving](docs/solving.md) | Statuses, options, stopping, several answers, errors, goroutines |

The [API reference](https://pkg.go.dev/github.com/egoisutolabs/cpsatgo/cpsat)
documents every method, and [`examples/`](examples/README.md) has five complete
programs.

## Other ways to use CP-SAT from Go

- **OR-Tools has a Go package** in
  [`ortools/sat/go/cpmodel`](https://github.com/google/or-tools/tree/stable/ortools/sat/go/cpmodel).
  It has rules that cpsatgo does not, such as routes, reservoirs and automata.
  It is built with Bazel, and `go get` cannot fetch it because the OR-Tools
  repository is too large for a Go module.
- **[irfansharif/solver](https://github.com/irfansharif/solver)** uses OR-Tools
  9.1 and is also built with Bazel.

For problems with decimals, see cpsatgo's sibling
[scipgo](https://github.com/egoisutolabs/scipgo).

## Status

cpsatgo is pre-1.0 and its API may still change. It is tested on macOS and Linux
against OR-Tools 9.15 on every push.

## Contributing

Bug reports, questions and pull requests are welcome. See the
[contributing guide](CONTRIBUTING.md).

## License

cpsatgo is licensed under the [MIT License](LICENSE), Copyright (c) 2026
[Egoisuto Labs](https://egoisuto.com).

The code under `internal/` is generated from OR-Tools files, which are under the
Apache License 2.0; see [`LICENSE-or-tools`](LICENSE-or-tools) and
[`NOTICE`](NOTICE), and keep both with any redistribution. OR-Tools itself is
linked, not bundled.
