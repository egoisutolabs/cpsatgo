// Plan who is on call each day, with nobody on call two days in a row.
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/egoisutolabs/cpsatgo/cpsat"
)

func main() {
	people := []string{"Ana", "Ben", "Chloe"}
	days := []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat"}
	dislikes := [][]int64{ // how much each person would mind each day
		{3, 2, 3, 0, 9, 9},
		{2, 1, 0, 3, 4, 0},
		{0, 2, 2, 2, 3, 3},
	}

	model := cpsat.NewModel()
	onCall := make([][]cpsat.Var, len(people)) // 1 if this person has this day
	var total []cpsat.Term
	for p := range people {
		var count []cpsat.Term
		for d := range days {
			onCall[p] = append(onCall[p], model.AddBool())
			count = append(count, onCall[p][d].Times(1))
			total = append(total, onCall[p][d].Times(dislikes[p][d]))
			if d > 0 {
				model.AddAtMostOne(onCall[p][d-1], onCall[p][d]) // no two days in a row
			}
		}
		model.AddEqual(count, 2) // two days each
	}
	for d := range days {
		model.AddExactlyOne(onCall[0][d], onCall[1][d], onCall[2][d]) // one person a day
	}
	model.Minimize(total)

	result, err := model.Solve(context.Background(), cpsat.DefaultOptions())
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result.Status(), result.Total())
	for d, day := range days {
		for p, person := range people {
			if yes, _ := result.Value(onCall[p][d]); yes == 1 {
				fmt.Println(day, person)
			}
		}
	}

	if result.Status() != cpsat.Optimal || result.Total() != 5 {
		log.Fatal("want Optimal 5")
	}
}
