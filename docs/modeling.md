# Modeling

A model has variables, constraints that limit them, and a total to make as low
or as high as possible. Everything is a whole number.

## Variables

```go
model := cpsat.NewModel()
boxes := model.AddInt(0, 40) // from 0 to 40, both included
open := model.AddBool()      // 0 or 1
```

Every variable needs limits. Closer limits usually make the solve faster.

## Sums

A sum is a slice of terms, and a term is a variable times a whole number:

```go
model.AddAtMost([]cpsat.Term{x.Times(2), y.Times(1)}, 100) // 2x + y <= 100
model.AddAtLeast([]cpsat.Term{x.Times(1), y.Times(-1)}, 3) // x - y >= 3
model.AddEqual([]cpsat.Term{x.Times(1), y.Times(1)}, 12)   // x + y = 12
```

A variable may appear more than once in a sum.

## At most one, or exactly one

`AddAtMostOne` allows no more than one of its variables to be 1:

```go
model.AddAtMostOne(morning, afternoon, evening)
```

`AddExactlyOne` also rules out choosing none:

```go
model.AddExactlyOne(road, rail, air)
```

The variables of both must be limited to 0 and 1.

## If one, then the other

`OnlyIf` and `Unless` give a sum conditions. When they do not hold, the sum is
ignored:

```go
// A rush order has at least 20 units.
model.AddAtLeast([]cpsat.Term{units.Times(1)}, 20).OnlyIf(rush)

// Nothing ships unless the warehouse is open.
model.AddEqual([]cpsat.Term{ship.Times(1)}, 0).Unless(open)
```

`OnlyIf` needs its variables to be 1 and `Unless` needs them to be 0. With
several, in one call or in many, all of them must hold. Each must be limited to
0 and 1.

Two common rules are also easy to write as sums that always apply:

```go
// If a is 1, b must be 1: a <= b.
model.AddAtMost([]cpsat.Term{a.Times(1), b.Times(-1)}, 0)

// Boxes can only be used if open is 1, up to 40: boxes <= 40 × open.
model.AddAtMost([]cpsat.Term{boxes.Times(1), open.Times(-40)}, 0)
```

## Tasks that cannot overlap

A task has a start, which is a variable, and a length. `AddNoOverlap` lets only
one of its tasks run at a time, for example when they share a machine:

```go
cut, drill := model.AddInt(0, 20), model.AddInt(0, 20)
model.AddNoOverlap(
	cpsat.Task{Start: cut, Length: 3},
	cpsat.Task{Start: drill, Length: 2},
)
```

A task may start exactly when another ends. The limits are on the start, so a
task of length 3 that starts at 20 ends at 23. A length cannot be below 0, and a
task of length 0 cannot be inside another one.

## Tasks that may not happen

`OnlyIf` gives a task conditions. The task counts only if all of them are 1, and
is ignored otherwise. A job that can go on either of two machines is one task on
each, with the same start:

```go
start, onA, onB := model.AddInt(0, 20), model.AddBool(), model.AddBool()
model.AddExactlyOne(onA, onB)
tasksA = append(tasksA, cpsat.Task{Start: start, Length: 3, OnlyIf: []cpsat.Var{onA}})
tasksB = append(tasksB, cpsat.Task{Start: start, Length: 3, OnlyIf: []cpsat.Var{onB}})

// Once every job is in both lists:
model.AddNoOverlap(tasksA...)
model.AddNoOverlap(tasksB...)
```

Each condition must be limited to 0 and 1. Sums that use the start of an ignored
task still apply.

## Tasks with a flexible length

With `LengthVar` instead of `Length`, the solver decides how long a task takes:

```go
clean := model.AddInt(2, 6) // 2 to 6 hours
model.AddNoOverlap(
	cpsat.Task{Start: first, LengthVar: clean},
	cpsat.Task{Start: second, Length: 3},
)

// Both end by 7.
model.AddAtMost([]cpsat.Term{first.Times(1), clean.Times(1)}, 7)
model.AddAtMost([]cpsat.Term{second.Times(1)}, 4)
```

The lowest limit of a `LengthVar` cannot be below 0. A task cannot have both a
`Length` and a `LengthVar`.

## Tasks that share a capacity

`AddCapacity` limits how much the tasks that run at the same time use in total,
for example of five staff:

```go
model.AddCapacity(5,
	cpsat.Use{Task: cpsat.Task{Start: unload, Length: 3}, Amount: 2},
	cpsat.Use{Task: cpsat.Task{Start: pack, Length: 4}, Amount: 3},
	cpsat.Use{Task: cpsat.Task{Start: load, Length: 2}, Amount: 2},
)
```

These tasks can be optional and have flexible lengths too. An amount cannot be
below 0. A task with an amount or a length of 0 uses nothing.

## Boxes that cannot overlap

`AddNoOverlap2D` keeps boxes apart in two directions at once, for example to load
a truck or lay out a page. The sides of a box are tasks: `X` starts at its left
edge and is as long as the box is wide, and `Y` does the same from the bottom:

```go
// Boxes of 2 by 2 in a strip that is 4 wide, so x is at most 2.
x, y := model.AddInt(0, 2), model.AddInt(0, 50)
boxes = append(boxes, cpsat.Box{
	X: cpsat.Task{Start: x, Length: 2},
	Y: cpsat.Task{Start: y, Length: 2},
})

// Once every box is in the list:
model.AddNoOverlap2D(boxes...)
```

Boxes may touch, but a box with a side of 0 cannot be inside another one. The
sides can have flexible lengths. If they have conditions, the box counts only
when the conditions of both sides hold.

## The total

```go
model.Minimize([]cpsat.Term{x.Times(3), y.Times(5)})
```

This makes the total as low as possible. `Maximize` takes the same terms and
makes it as high as possible. A model has one total, so a second call to either
replaces the first. Without a total, `Solve` looks for any answer.

For decimals, change the unit: count cents instead of dollars.

## A starting answer

If you already have an answer, even a poor one, suggest it. CP-SAT can then
spend its time on finding a better one:

```go
for v, value := range known {
	model.SuggestValue(v, value)
}
```

Suggestions do not have to cover every variable or fit the constraints. They
never change which answers are allowed.

## Mistakes

The methods above return no errors. `Solve` reports the first mistake as an
`*InvalidModelError`; see [Solving](solving.md#errors).

CP-SAT's own errors say `var #0` for the first variable. To see which one that
is, give it a name:

```go
boxes := model.AddInt(5, 2) // the limits are in the wrong order
model.Name(boxes, "boxes")

_, err := model.Solve(ctx, cpsat.DefaultOptions()) // ... var #0 ... name: "boxes" ...
```

A name must be valid UTF-8, and it does not change the answer.

Errors about constraints still use numbers. Print the model to look them up:

```go
fmt.Println(model)
```

This lists every variable with its name, then every constraint, both in the order
that CP-SAT counts them, starting from 0. `AddNoOverlap` and `AddCapacity` add one
constraint for each task and then one more, and `AddNoOverlap2D` adds two for each
box and then one more. Where a variable must be 0 instead of 1, as in `Unless`, -1
stands for variable 0, -2 for variable 1, and so on. After `Maximize`, the numbers
of the total are negated and followed by `scaling_factor: -1`.

A task with a `LengthVar` also adds a variable named `end of a task`, and a sum
that sets it.

The text is for people. Its spacing can differ between builds, so do not parse it
or compare it.
