# Solving

```go
result, err := model.Solve(ctx, cpsat.DefaultOptions())
if err != nil {
	return err
}
if value, ok := result.Value(x); ok {
	fmt.Println(result.Status(), result.Total(), value)
}
```

## Status

| Status | Meaning | Has an answer? |
| --- | --- | --- |
| `Optimal` | Proven to have the best total | Yes |
| `Feasible` | Stopped early with an answer that may not be the best | Yes |
| `Infeasible` | Proven that no answer exists | No |
| `Unknown` | Stopped early with no answer | No |

These are results, not errors. `Value` and `Bound` return `ok == false` when
there is no answer.

The best total is the lowest after `Minimize` and the highest after `Maximize`.

`Bound` is a total that no answer can beat. After `Feasible`, the gap between
`Total` and `Bound` is the most that could still be gained.

## Options

A field left at zero has its default, so set only what you need:

```go
result, err := model.Solve(ctx, cpsat.Options{TimeLimit: 10 * time.Second})
```

| Field | Default | Notes |
| --- | --- | --- |
| `TimeLimit` | none | |
| `StepLimit` | none | Counts work, not seconds |
| `GapLimit` | none | How close to the best total is good enough |
| `Workers` | 1 | Threads for one solve |
| `Seed` | 1 | Changes the order of the search |
| `LinearizationLevel` | 1 | -1, 1 or 2 |
| `Log` | none | Where to write CP-SAT's log |

**If a solve is slow**, try `LinearizationLevel: 2` first when most variables are
0 or 1. It can be many times faster. Then try more `Workers`.

To see where the time goes, ask for CP-SAT's own log:

```go
var log bytes.Buffer
result, err := model.Solve(ctx, cpsat.Options{Log: &log})
```

It shows how large the model is, how CP-SAT made it smaller, and when each better
answer and bound was found. It is written in one piece when the solve ends, also
when a limit or the context stopped it and when CP-SAT rejected the model. There is
no log if cpsatgo finds a mistake first, because CP-SAT then does not run. The
answer is the same with and without a log.

**If you need the same answer every time**, keep one worker and use `StepLimit`
instead of `TimeLimit`. A time limit can stop at a different point when the
computer is busy.

**If several solves share one limit**, give each what the ones before it left
over. `Steps` says how much work a solve took:

```go
const limit = 0.5
first, err := a.Solve(ctx, cpsat.Options{StepLimit: limit})
// ...
if left := limit - first.Steps(); left > 0 {
	second, err := b.Solve(ctx, cpsat.Options{StepLimit: left})
	// ...
}
```

Check that `left` is above 0, because a solve can go slightly past its limit. A
`StepLimit` of 0 means no limit, and a negative one is an `*InvalidOptionsError`.
Keep one worker for this. With four, one solve can take several times its limit
and leave nothing for the next.

`Steps` can be 0 for a trivial model. Do not compare it between versions of
OR-Tools.

**If a good answer is enough**, set `GapLimit`. Proving the last few percent can
take far longer than finding a good answer. This stops once the total is proven
to be within 5% of the best:

```go
result, err := model.Solve(ctx, cpsat.Options{GapLimit: 0.05})
```

The gap is the difference between `Total` and `Bound`, as a share of the total's
size. The status is `Feasible`, or `Optimal` if the two are equal. Set a time or
step limit as well if the solve must end even when it cannot get that close.

## Stopping

A solve can be stopped by a limit or by its context. Both give you the best
answer so far, but only the context is an error:

| | `err` | `result` |
| --- | --- | --- |
| `Options.TimeLimit`, `StepLimit` or `GapLimit` | `nil` | The best answer so far |
| The context is cancelled or its deadline passes | `ctx.Err()` | The best answer so far |
| The solve finishes first | `nil` | The final answer |

```go
ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
defer cancel()

result, err := model.Solve(ctx, cpsat.Options{})
if errors.Is(err, context.DeadlineExceeded) {
	// result is never nil here, but it may have no answer.
	if value, ok := result.Value(x); ok {
		fmt.Println("best so far:", result.Total(), value)
	}
}
```

If the context has already ended, the solve does not start and the status is
`Unknown`.

Ctrl-C is left to your program. To stop a solve with it, use a context from
`signal.NotifyContext`.

## Several answers

`SolveMany` returns the best few answers instead of one, the best first:

```go
answers, all, err := model.SolveMany(ctx, cpsat.DefaultOptions(), 3)
if err != nil {
	return err
}
for _, answer := range answers {
	fmt.Println(answer.Total())
}
```

`all` is true if there are no more answers. If there are exactly 3, `all` is still
false, because `SolveMany` stops there and does not look for a fourth.

Any two answers have a different value for at least one variable. If only some
variables matter to you, list them last. Answers that differ only elsewhere are
then left out:

```go
answers, all, err := model.SolveMany(ctx, options, 3, road, rail, air)
```

The limits in `Options` are for the whole call. If one of them stops it, `err` is
`nil`, `all` is false, and the last answer may be `Feasible`. With an error, such as
from a context that ends, you still get the answers found so far.

Every answer takes another solve, and each is a little slower than the last, so
`SolveMany` suits tens of answers. On two small models, 1,000 took 2 and 44
seconds.

## Errors

| Error | Cause |
| --- | --- |
| `*InvalidModelError` | A variable from another model or one that was never set, limits in the wrong order, numbers too large, a name that is not valid UTF-8, a combination of the wrong length, a divisor that can be 0, an empty list in `AddLookup`, an `Amount` below 0, or a variable that is not limited to 0 and 1 in `AddAtMostOne`, `AddExactlyOne`, `AddOdd`, `OnlyIf`, `Unless` or `Task.OnlyIf` |
| `*InvalidOptionsError` | An option with a value that cannot be used, or asking `SolveMany` for fewer than 1 answer |
| `ctx.Err()` | The context ended first. This is the only error from `Solve` that comes with a result |

```go
var invalid *cpsat.InvalidModelError
if errors.As(err, &invalid) {
	log.Println("fix the model:", invalid.Reason)
}
```

The reason ends with the line of the bad call, such as `(main.go:24)`. When it
comes from CP-SAT, it has no line and gives variables and constraints by number,
counting from 0 in the order they were added. To find them, name the variables
and print the model; see [Modeling](modeling.md#mistakes).

## Goroutines

Several solves can run at once, of different models or of the same one. Do not
change a model while it is being solved. Each solve uses `Workers` threads, so
with many solves at once it is usually best to keep one worker each. They must
not share a `Log` unless it can be written to from several goroutines.
