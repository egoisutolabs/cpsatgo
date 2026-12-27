package cpsat

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/egoisutolabs/cpsatgo/internal/cpmodel"
)

// SolveMany looks for several answers, the best one first, and stops once it has
// most of them. Any two have different values for at least one variable in
// differ, or for at least one variable of the model if differ is empty.
//
// all is true if there are no more answers. It is false if SolveMany stopped
// without knowing that, which it also does after most answers.
//
// The limits in options are for the whole call. If one of them stops it, the
// last answer can be [Feasible]. All the others are [Optimal], which here means
// the best apart from those before it. Bound leaves those out too.
//
// The errors are the same as from [Model.Solve]. They come with the answers
// found so far. The model does not change.
//
// Each answer takes another solve, and each solve is a little slower than the
// last, so this suits tens of answers and not thousands.
func (m *Model) SolveMany(ctx context.Context, options Options, most int, differ ...Var) (answers []*Result, all bool, err error) {
	start, timeLimit := time.Now(), options.TimeLimit
	if most < 1 {
		return nil, false, &InvalidOptionsError{fmt.Sprintf("most is %d, not at least 1", most)}
	}
	found := &cpmodel.TableConstraintProto{Negated: true} // allows none of its values
	for _, v := range differ {
		if v.model != m { // not owns, which would change m
			return nil, false, &InvalidModelError{Reason: "SolveMany was given a variable from another model"}
		}
		found.Vars = append(found.Vars, v.index)
	}
	if len(differ) == 0 {
		for i := range m.proto.Variables {
			found.Vars = append(found.Vars, int32(i))
		}
	}

	rest := &Model{firstBad: m.firstBad} // a copy of m without the answers so far
	proto.Merge(&rest.proto, &m.proto)
	for {
		result, err := rest.Solve(ctx, options)
		if result != nil && result.values != nil {
			result.model = m
			answers = append(answers, result)
		}
		var invalid *InvalidModelError
		switch {
		case errors.As(err, &invalid) && invalid.Reason == "":
			// CP-SAT does this to a table with limits beyond about ±2.3 × 10¹⁸.
			return answers, false, &InvalidModelError{Reason: "the limits of a variable are too large for SolveMany"}
		case err != nil:
			return answers, false, err
		case result.status == Infeasible:
			return answers, true, nil
		case result.status != Optimal:
			return answers, false, nil
		case len(found.Vars) == 0: // no other answer can be different
			return answers, true, nil
		case len(answers) == most:
			return answers, false, nil
		}

		// Give the next solve what is left of each limit. 0 would mean no limit.
		if options.StepLimit > 0 {
			if options.StepLimit -= result.steps; options.StepLimit <= 0 {
				return answers, false, nil
			}
		}
		if timeLimit > 0 {
			if options.TimeLimit = timeLimit - time.Since(start); options.TimeLimit <= 0 {
				return answers, false, nil
			}
		}

		for _, v := range found.Vars {
			found.Values = append(found.Values, result.values[v])
		}
		if len(answers) == 1 {
			rest.proto.Constraints = append(rest.proto.Constraints, &cpmodel.ConstraintProto{
				Constraint: &cpmodel.ConstraintProto_Table{Table: found},
			})
		}
	}
}
