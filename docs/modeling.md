# Modeling

A model has variables, constraints that limit them, and a total to make as low
as possible. Everything is a whole number.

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

## At most one

`AddAtMostOne` allows no more than one of its variables to be 1:

```go
model.AddAtMostOne(morning, afternoon, evening)
```

For exactly one, use `AddEqual` with a sum of 1.

## If one, then the other

Two common rules are easy to write as sums of variables that are 0 or 1:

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

## The total

```go
model.Minimize([]cpsat.Term{x.Times(3), y.Times(5)})
```

To maximize, negate each number and then negate `result.Total()`. A second call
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
