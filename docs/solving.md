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
| `Optimal` | Proven to have the lowest total | Yes |
| `Feasible` | Stopped early with an answer that may not be the lowest | Yes |
| `Infeasible` | Proven that no answer exists | No |
| `Unknown` | Stopped early with no answer | No |

These are results, not errors. `Value` and `Bound` return `ok == false` when
there is no answer.

`Bound` is a total that no answer can be lower than. After `Feasible`, the gap
between `Total` and `Bound` is the most that could still be saved.

## Options

A field left at zero has its default, so set only what you need:

```go
result, err := model.Solve(ctx, cpsat.Options{TimeLimit: 10 * time.Second})
```

| Field | Default | Notes |
| --- | --- | --- |
| `TimeLimit` | none | |
| `StepLimit` | none | Counts work, not seconds |
| `Workers` | 1 | Threads for one solve |
| `Seed` | 1 | Changes the order of the search |
| `LinearizationLevel` | 1 | -1, 1 or 2 |

**If a solve is slow**, try `LinearizationLevel: 2` first when most variables are
0 or 1. It can be many times faster. Then try more `Workers`.

**If you need the same answer every time**, keep one worker and use `StepLimit`
instead of `TimeLimit`. A time limit can stop at a different point when the
computer is busy.

## Stopping

A solve can be stopped by a limit or by its context. Both give you the best
answer so far, but only the context is an error:

| | `err` | `result` |
| --- | --- | --- |
| `Options.TimeLimit` or `StepLimit` | `nil` | The best answer so far |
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

## Errors

| Error | Cause |
| --- | --- |
| `*InvalidModelError` | A variable from another model, limits in the wrong order, numbers too large, or a variable that is not limited to 0 and 1 in `AddAtMostOne`, `AddExactlyOne`, `OnlyIf` or `Unless` |
| `*InvalidOptionsError` | An option with a value that cannot be used |
| `ctx.Err()` | The context ended first. This is the only error that comes with a result |

```go
var invalid *cpsat.InvalidModelError
if errors.As(err, &invalid) {
	log.Println("fix the model:", invalid.Reason)
}
```

When the reason comes from CP-SAT, it names variables and constraints by number,
counting from 0 in the order they were added.

## Goroutines

Several solves can run at once, of different models or of the same one. Do not
change a model while it is being solved. Each solve uses `Workers` threads, so
with many solves at once it is usually best to keep one worker each.
