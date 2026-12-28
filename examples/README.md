# Examples

Each folder is a complete program. Run one from the top of the repository:

```bash
go run ./examples/knapsack
```

Every example checks its own result and exits nonzero if it is wrong. CI runs all
of them.

| Example | Shows |
| --- | --- |
| [`create_and_solve`](create_and_solve) | A first model with two variables, and how to maximize |
| [`knapsack`](knapsack) | Choosing items, and reading which were chosen |
| [`on_call`](on_call) | A rota: one person a day, two days each, never two in a row |
| [`assignment`](assignment) | Exactly one worker per task, at most one task per worker |
| [`stop_early`](stop_early) | A starting answer, a time limit, and how good the answer is |
