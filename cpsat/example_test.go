package cpsat_test

import (
	"context"
	"fmt"

	"github.com/egoisutolabs/cpsatgo/cpsat"
)

// Three choices cost 25, 17 and 25. The third uses up both items that the first
// two use up separately, and each item must be used exactly once.
func Example() {
	model := cpsat.NewModel()
	first, second, both := model.AddBool(), model.AddBool(), model.AddBool()

	model.AddEqual([]cpsat.Term{first.Times(1), both.Times(1)}, 1)
	model.AddEqual([]cpsat.Term{second.Times(1), both.Times(1)}, 1)
	model.Minimize([]cpsat.Term{first.Times(25), second.Times(17), both.Times(25)})

	result, err := model.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(result.Status(), result.Total())
	for _, v := range []cpsat.Var{first, second, both} {
		value, _ := result.Value(v)
		fmt.Print(value, " ")
	}
	// Output:
	// Optimal 25
	// 0 0 1
}

// Schedule three jobs on one machine, minimizing their total waiting time.
func ExampleModel_AddNoOverlap() {
	m := cpsat.NewModel()
	jobs := []cpsat.Task{
		{Start: m.AddInt(0, 9), Length: 3},
		{Start: m.AddInt(0, 9), Length: 2},
		{Start: m.AddInt(0, 9), Length: 4},
	}
	m.AddNoOverlap(jobs...)
	m.Minimize([]cpsat.Term{
		jobs[0].Start.Times(1), jobs[1].Start.Times(1), jobs[2].Start.Times(1),
	})

	result, err := m.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		fmt.Println(err)
		return
	}
	for i, name := range []string{"cut", "drill", "paint"} {
		start, _ := result.Value(jobs[i].Start)
		fmt.Println(name, "starts at", start)
	}
	// Output:
	// cut starts at 2
	// drill starts at 0
	// paint starts at 5
}

// A rush order pays 12 extra but raises the minimum order from 5 to 20 units.
func ExampleConstraint_OnlyIf() {
	m := cpsat.NewModel()
	units, rush := m.AddInt(5, 25), m.AddBool()
	m.AddAtLeast([]cpsat.Term{units.Times(1)}, 20).OnlyIf(rush)
	m.Minimize([]cpsat.Term{units.Times(1), rush.Times(-12)})

	result, err := m.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		fmt.Println(err)
		return
	}
	n, _ := result.Value(units)
	priority, _ := result.Value(rush)
	fmt.Println(result.Status(), "units", n, "rush", priority)
	// Output:
	// Optimal units 5 rush 0
}

// Assign each job to exactly one machine. Both options share a start time.
func ExampleTask_onlyIf() {
	m := cpsat.NewModel()
	finish := m.AddInt(0, 12)
	var first, second []cpsat.Task
	for _, hours := range []int64{4, 3, 2, 3} {
		start := m.AddInt(0, 12-hours)
		a, b := m.AddBool(), m.AddBool()
		m.AddExactlyOne(a, b)
		first = append(first, cpsat.Task{Start: start, Length: hours, OnlyIf: []cpsat.Var{a}})
		second = append(second, cpsat.Task{Start: start, Length: hours, OnlyIf: []cpsat.Var{b}})
		m.AddAtLeast([]cpsat.Term{finish.Times(1), start.Times(-1)}, hours)
	}
	m.AddNoOverlap(first...)
	m.AddNoOverlap(second...)
	m.Minimize([]cpsat.Term{finish.Times(1)})

	result, err := m.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("all done at", result.Total())
	// Output:
	// all done at 6
}

// Share five staff between three jobs. Jobs may overlap if enough staff are free.
func ExampleModel_AddCapacity() {
	m := cpsat.NewModel()
	finish := m.AddInt(0, 9)
	var uses []cpsat.Use
	for _, job := range []struct{ hours, staff int64 }{{3, 2}, {4, 3}, {2, 2}} {
		start := m.AddInt(0, 9-job.hours)
		uses = append(uses, cpsat.Use{
			Task:   cpsat.Task{Start: start, Length: job.hours},
			Amount: job.staff,
		})
		m.AddAtLeast([]cpsat.Term{finish.Times(1), start.Times(-1)}, job.hours)
	}
	m.AddCapacity(5, uses...)
	m.Minimize([]cpsat.Term{finish.Times(1)})

	result, err := m.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("all done at", result.Total())
	// Output:
	// all done at 5
}

// Pack boxes in a truck four units wide. X runs across the truck, Y along it.
func ExampleModel_AddNoOverlap2D() {
	m := cpsat.NewModel()
	length := m.AddInt(0, 8)
	var boxes []cpsat.Box
	for _, size := range []struct{ w, h int64 }{{2, 3}, {2, 2}, {4, 2}, {2, 1}} {
		y := m.AddInt(0, 8-size.h)
		boxes = append(boxes, cpsat.Box{
			X: cpsat.Task{Start: m.AddInt(0, 4-size.w), Length: size.w},
			Y: cpsat.Task{Start: y, Length: size.h},
		})
		m.AddAtLeast([]cpsat.Term{length.Times(1), y.Times(-1)}, size.h)
	}
	m.AddNoOverlap2D(boxes...)
	m.Minimize([]cpsat.Term{length.Times(1)})

	result, err := m.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println("the load is", result.Total(), "long")
	// Output:
	// the load is 5 long
}

// Ask for the two cheapest ways to send a parcel, best first.
func ExampleModel_SolveMany() {
	m := cpsat.NewModel()
	road, rail, air := m.AddBool(), m.AddBool(), m.AddBool()
	m.AddExactlyOne(road, rail, air)
	m.Minimize([]cpsat.Term{road.Times(5), rail.Times(3), air.Times(9)})

	answers, all, err := m.SolveMany(context.Background(), cpsat.DefaultOptions(), 2)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, answer := range answers {
		fmt.Println(answer.Total())
	}
	fmt.Println("no more answers:", all)
	// Output:
	// 3
	// 5
	// no more answers: false
}
