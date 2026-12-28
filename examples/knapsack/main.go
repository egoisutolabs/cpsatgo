// Pick the most valuable items that fit in a bag.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/egoisutolabs/cpsatgo/cpsat"
)

func main() {
	values := []int64{10, 13, 7, 4, 9, 12}
	weights := []int64{5, 7, 4, 3, 5, 6}
	const capacity = 15

	model := cpsat.NewModel()
	take := make([]cpsat.Var, len(values))
	var weight, value []cpsat.Term
	for i := range values {
		take[i] = model.AddBool()
		weight = append(weight, take[i].Times(weights[i]))
		value = append(value, take[i].Times(values[i]))
	}
	model.AddAtMost(weight, capacity)
	model.Maximize(value)

	result, err := model.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Status(), "value", result.Total())
	for i, v := range take {
		if taken, _ := result.Value(v); taken == 1 {
			fmt.Printf("take item %d (value %d, weight %d)\n", i, values[i], weights[i])
		}
	}

	if result.Status() != cpsat.Optimal || result.Total() != 29 {
		log.Fatal("want Optimal 29")
	}
}
