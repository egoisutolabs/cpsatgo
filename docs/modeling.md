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
that CP-SAT counts them, starting from 0. `AddNoOverlap` adds one constraint for
each task and then one more. Where a variable must be 0 instead of 1, as in
`Unless`, -1 stands for variable 0, -2 for variable 1, and so on. `AddSmallest`
is listed as `lin_max`, the largest, of the same variables times -1. After
`Maximize`, the numbers of the total are negated and followed by
`scaling_factor: -1`.

The text is for people. Its spacing can differ between builds, so do not parse it
or compare it.
