// A first model: two whole-number variables and two limits.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/egoisutolabs/cpsatgo/cpsat"
)

func main() {
	// Maximize 3x + 4y, where 2x + y <= 100 and x + 2y <= 80.
	model := cpsat.NewModel()
	x, y := model.AddInt(0, 1000), model.AddInt(0, 1000)
	model.AddAtMost([]cpsat.Term{x.Times(2), y.Times(1)}, 100)
	model.AddAtMost([]cpsat.Term{x.Times(1), y.Times(2)}, 80)
	model.Maximize([]cpsat.Term{x.Times(3), y.Times(4)})

	result, err := model.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}
	xValue, _ := result.Value(x)
	yValue, _ := result.Value(y)
	fmt.Println(result.Status(), result.Total(), "with x =", xValue, "and y =", yValue)

	if result.Status() != cpsat.Optimal || result.Total() != 200 {
		log.Fatal("want Optimal 200")
	}
}
