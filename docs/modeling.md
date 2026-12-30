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

A variable can also skip values, for example when an order is either nothing or
from 20 to 40:

```go
order := model.AddIntFrom(cpsat.Range{Least: 0, Most: 0}, cpsat.Range{Least: 20, Most: 40})
```

## Sums

A sum is a slice of terms, and a term is a variable times a whole number:

```go
model.AddAtMost([]cpsat.Term{x.Times(2), y.Times(1)}, 100) // 2x + y <= 100
model.AddAtLeast([]cpsat.Term{x.Times(1), y.Times(-1)}, 3) // x - y >= 3
model.AddEqual([]cpsat.Term{x.Times(1), y.Times(1)}, 12)   // x + y = 12
```

A variable may appear more than once in a sum.

## At most one, exactly one, or an odd number

`AddAtMostOne` allows no more than one of its variables to be 1:

```go
model.AddAtMostOne(morning, afternoon, evening)
```

`AddExactlyOne` also rules out choosing none:

```go
model.AddExactlyOne(road, rail, air)
```

For an odd number of choices, use `AddOdd`:

```go
model.AddOdd(hall, stairs, porch) // one or three of them
```

For an even number, add a variable that is always 1: `model.AddInt(1, 1)`.

The variables of all three must be limited to 0 and 1.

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

## All different

`AddAllDifferent` gives every variable a value of its own, such as a seat for
each person:

```go
model.AddAllDifferent(anna, ben, chloe)
```

## Listed combinations

`AddAllowed` takes the only combinations that may be used, one row for each. This
suits rules that are easier to list than to write as a sum:

```go
// The sizes and colours in stock.
model.AddAllowed([]cpsat.Var{size, colour},
	[]int64{1, 0},
	[]int64{2, 4},
	[]int64{3, 1},
)
```

`AddForbidden` takes the same arguments and rules the rows out. Every row needs
one value for each variable.

## Arithmetic between variables

A term multiplies a variable only by a fixed number. These methods set one
variable, the first, from others:

| Method | Makes `target` equal to |
| --- | --- |
| `AddLargest(target, a, b, c)` | The largest of `a`, `b` and `c` |
| `AddSmallest(target, a, b, c)` | The smallest of them |
| `AddProduct(target, a, b)` | `a × b`, and any number of factors works |
| `AddQuotient(target, a, b)` | `a / b`, rounded toward zero as in Go |
| `AddRemainder(target, a, b)` | `a % b`, with the sign of `a` as in Go |
| `AddLookup(target, position, list...)` | The variable at `position` in `list`, counting from 0 |

```go
area := model.AddInt(0, 400) // room for the largest product
model.AddProduct(area, width, height)
```

An answer outside the limits of `target` is not allowed, so give it enough room.
For a fixed number, use a variable with one value, such as `model.AddInt(7, 7)`.

The limits of a divisor must leave out 0, even if another rule already does. For
`AddRemainder` it must also be above 0, so start it at 1: `model.AddInt(1, 9)`.

Keep the limits of these variables as close as you can. With `AddRemainder`,
CP-SAT can run for several seconds past a limit or a cancelled context if the
divisor is not fixed and the number can be below 0, above 0 and as large as 100
million.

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

The capacity times the time from the earliest start to the latest end can be at
most 2⁶¹, about 2.3 × 10¹⁸. If yours is higher, use larger units, such as minutes
instead of nanoseconds or megabytes instead of bytes.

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
when the conditions of both sides hold. The area in which the boxes can be has the
same limit of 2⁶¹.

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
`*InvalidModelError`, with the line of your program that made it:

```go
boxes := model.AddInt(0, 9)
model.Name(boxes, "boxes")
model.AddExactlyOne(model.AddBool(), boxes) // main.go, line 24

_, err := model.Solve(ctx, cpsat.DefaultOptions())
// cpsat: invalid model: AddExactlyOne was given "boxes" from 0 to 9, but it needs one from 0 to 1 (main.go:24)
```

Name a variable before you use it, or the error says `a variable from 0 to 9`. A
name must be valid UTF-8, and it does not change the answer.

A few mistakes are only found by CP-SAT, when `Solve` runs: limits that are too
wide, and sums and other numbers that could grow too large. Those errors have no
line. They say `var #0` for the first variable, and also show its name:

```go
crates := model.AddInt(0, math.MaxInt64) // too wide
model.Name(crates, "crates")

_, err := model.Solve(ctx, cpsat.DefaultOptions()) // ... var #0 ... name: "crates" ...
```

They use numbers for constraints too. Print the model to look them up:

```go
fmt.Println(model)
```

This lists every variable with its name, then every constraint, both in the order
that CP-SAT counts them, starting from 0. `AddNoOverlap` and `AddCapacity` add one
constraint for each task and then one more, and `AddNoOverlap2D` adds two for each
box and then one more. Where a variable must be 0 instead of 1, as in `Unless`, -1
stands for variable 0, -2 for variable 1, and so on. `AddSmallest` is listed as
`lin_max`, the largest, of the same variables times -1. After `Maximize`, the
numbers of the total are negated and followed by `scaling_factor: -1`.

A task with a `LengthVar` also adds a variable named `end of a task`, and a sum
that sets it.

Two more things avoid mistakes in CP-SAT and do not change the answer.
`AddCapacity` lists its times doubled if an optional task can have length 1. If
any box has a `LengthVar`, `AddNoOverlap2D` lists the optional boxes without their
conditions. It adds variables named `left edge of a box` and `width of a box`, and
sums that move the box to the right of all others, with width 0, when it does not
count.

The text is for people. Its spacing can differ between builds, so do not parse it
or compare it.
