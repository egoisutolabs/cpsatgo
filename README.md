# cpsatgo

[![Go Reference](https://pkg.go.dev/badge/github.com/egoisutolabs/cpsatgo/cpsat.svg)](https://pkg.go.dev/github.com/egoisutolabs/cpsatgo/cpsat)
[![CI](https://github.com/egoisutolabs/cpsatgo/actions/workflows/ci.yml/badge.svg)](https://github.com/egoisutolabs/cpsatgo/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/egoisutolabs/cpsatgo)](https://goreportcard.com/report/github.com/egoisutolabs/cpsatgo)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Go bindings for CP-SAT, the solver for whole-number optimisation problems in
Google's [OR-Tools](https://github.com/google/or-tools). It needs no Bazel. For
problems with decimals, see its sibling
[scipgo](https://github.com/egoisutolabs/scipgo).

```go
model := cpsat.NewModel()
first, second, both := model.AddBool(), model.AddBool(), model.AddBool()

model.AddEqual([]cpsat.Term{first.Times(1), both.Times(1)}, 1)
model.AddEqual([]cpsat.Term{second.Times(1), both.Times(1)}, 1)
model.Minimize([]cpsat.Term{first.Times(25), second.Times(17), both.Times(25)})

result, err := model.Solve(ctx, cpsat.DefaultOptions())
if err != nil {
	return err
}
fmt.Println(result.Status(), result.Total()) // Optimal 25
```

## Features

- **Small.** One package with variables, sums, at-most-one and exactly-one
  constraints, and a total to minimize or maximize.
- **Safe.** A mistake in a model is an error from `Solve`, with the reason. A
  variable used in the wrong model is caught, which CP-SAT itself cannot do.
- **Fits a Go service.** Solves stop on a `context.Context`, several can run at
  once, and Ctrl-C reaches your program.
- **Repeatable.** The defaults give the same answer every time.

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

## Documentation

| Guide | Covers |
| --- | --- |
| [Installation](docs/installation.md) | macOS, Linux, custom locations, build errors |
| [Modeling](docs/modeling.md) | Variables, constraints, the total, starting answers |
| [Solving](docs/solving.md) | Statuses, options, stopping, several answers, errors, goroutines |

The [API reference](https://pkg.go.dev/github.com/egoisutolabs/cpsatgo/cpsat)
documents every method, and [`examples/`](examples/README.md) has four complete
programs.

## Status

cpsatgo is pre-1.0 and its API may still change. It covers sums, choices,
listed combinations, arithmetic between variables, tasks that cannot overlap or
that share a capacity, and boxes that cannot overlap. Tasks can be optional and
have a flexible length. It is tested on macOS and Linux against OR-Tools 9.15 on
every push.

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
