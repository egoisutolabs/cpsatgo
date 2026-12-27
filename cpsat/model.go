// Package cpsat builds whole-number optimisation problems and solves them with
// CP-SAT, the constraint solver in Google's OR-Tools.
//
// Make a [Model], add variables and constraints to it, and call [Model.Solve].
// OR-Tools 9.15 must be installed; see the README.
package cpsat

import (
	"math"

	"github.com/egoisutolabs/cpsatgo/internal/cpmodel"
)

// Var is a whole-number variable of one [Model]. It can be compared with ==
// and used as a map key.
type Var struct {
	model *Model
	index int32
}

// Times returns the term n × v.
func (v Var) Times(n int64) Term { return Term{Var: v, Times: n} }

// Term is a variable multiplied by a whole number. A slice of terms is a sum,
// and the same variable may appear in it more than once.
type Term struct {
	Var   Var
	Times int64
}

// Model is a problem to solve. The zero value is an empty model, ready to use.
//
// The methods that build a model return no errors. [Model.Solve] reports the
// first bad call instead. Several goroutines may solve the same model at once,
// but not while another goroutine is still changing it.
type Model struct {
	proto       cpmodel.CpModelProto
	suggestions map[int32]int // variable index to its place in proto.SolutionHint
	firstBad    *InvalidModelError
}

// NewModel returns an empty model.
func NewModel() *Model { return &Model{} }

// AddInt adds a variable whose value is from least to most, both included.
// CP-SAT rejects limits outside about ±4.6 × 10¹⁸.
func (m *Model) AddInt(least, most int64) Var {
	m.proto.Variables = append(m.proto.Variables, &cpmodel.IntegerVariableProto{Domain: []int64{least, most}})
	return Var{model: m, index: int32(len(m.proto.Variables) - 1)}
}

// AddBool adds a variable that is 0 or 1.
func (m *Model) AddBool() Var { return m.AddInt(0, 1) }

// AddEqual requires the sum of terms to be exactly amount.
func (m *Model) AddEqual(terms []Term, amount int64) { m.addSum("AddEqual", terms, amount, amount) }

// AddAtLeast requires the sum of terms to be least or more.
func (m *Model) AddAtLeast(terms []Term, least int64) {
	m.addSum("AddAtLeast", terms, least, math.MaxInt64)
}

// AddAtMost requires the sum of terms to be most or less.
func (m *Model) AddAtMost(terms []Term, most int64) {
	m.addSum("AddAtMost", terms, math.MinInt64, most)
}

// AddAtMostOne allows no more than one of the variables to be 1. Each must be
// limited to 0 and 1, as those from [Model.AddBool] are.
func (m *Model) AddAtMostOne(bools ...Var) {
	literals := make([]int32, len(bools))
	for i, v := range bools {
		if !m.owns("AddAtMostOne", v) {
			return
		}
		literals[i] = v.index
	}
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_AtMostOne{AtMostOne: &cpmodel.BoolArgumentProto{Literals: literals}},
	})
}

// Minimize sets the total to make as low as possible, replacing any earlier
// one. To maximize, negate each Times. Without a call to Minimize, Solve looks
// for any answer.
func (m *Model) Minimize(terms []Term) {
	if vars, times, ok := m.split("Minimize", terms); ok {
		m.proto.Objective = &cpmodel.CpObjectiveProto{Vars: vars, Coeffs: times}
	}
}

// SuggestValue gives v a value in the starting answer. The suggestions need not
// cover every variable or fit the constraints. A value outside the limits of v
// is moved to the nearest one, and a second suggestion for v replaces the first.
func (m *Model) SuggestValue(v Var, value int64) {
	if !m.owns("SuggestValue", v) {
		return
	}
	// CP-SAT moves values too, but it rejects the two extremes of int64.
	limits := m.proto.Variables[v.index].Domain
	value = max(limits[0], min(value, limits[1]))
	if place, ok := m.suggestions[v.index]; ok { // CP-SAT rejects repeats
		m.proto.SolutionHint.Values[place] = value
		return
	}
	if m.suggestions == nil {
		m.suggestions = map[int32]int{}
		m.proto.SolutionHint = &cpmodel.PartialVariableAssignment{}
	}
	hint := m.proto.SolutionHint
	m.suggestions[v.index] = len(hint.Vars)
	hint.Vars, hint.Values = append(hint.Vars, v.index), append(hint.Values, value)
}

func (m *Model) addSum(call string, terms []Term, least, most int64) {
	vars, times, ok := m.split(call, terms)
	if !ok {
		return
	}
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_Linear{Linear: &cpmodel.LinearConstraintProto{
			Vars: vars, Coeffs: times, Domain: []int64{least, most},
		}},
	})
}

func (m *Model) split(call string, terms []Term) (vars []int32, times []int64, ok bool) {
	vars, times = make([]int32, len(terms)), make([]int64, len(terms))
	for i, term := range terms {
		if !m.owns(call, term.Var) {
			return nil, nil, false
		}
		vars[i], times[i] = term.Var.index, term.Times
	}
	return vars, times, true
}

// owns reports whether v came from m, and records a bad call if not. CP-SAT
// sees only the index, so it would use the wrong variable without a word.
func (m *Model) owns(call string, v Var) bool {
	if v.model == m {
		return true
	}
	if m.firstBad == nil {
		m.firstBad = &InvalidModelError{Reason: call + " was given a variable from another model"}
	}
	return false
}

// Task is something that starts at Start and takes Length. It ends at
// Start + Length, and another task may start at that moment.
type Task struct {
	Start  Var
	Length int64
}

// AddNoOverlap keeps every two of the tasks from running at the same time. A
// task with a Length of 0 cannot be inside another one. CP-SAT rejects a Length
// below 0.
func (m *Model) AddNoOverlap(tasks ...Task) {
	for _, task := range tasks {
		if !m.owns("AddNoOverlap", task.Start) {
			return
		}
	}
	intervals := make([]int32, len(tasks)) // places in proto.Constraints
	for i, task := range tasks {
		start, once := []int32{task.Start.index}, []int64{1}
		intervals[i] = int32(len(m.proto.Constraints))
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_Interval{Interval: &cpmodel.IntervalConstraintProto{
				Start: &cpmodel.LinearExpressionProto{Vars: start, Coeffs: once},
				Size:  &cpmodel.LinearExpressionProto{Offset: task.Length},
				End:   &cpmodel.LinearExpressionProto{Vars: start, Coeffs: once, Offset: task.Length},
			}},
		})
	}
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_NoOverlap{NoOverlap: &cpmodel.NoOverlapConstraintProto{Intervals: intervals}},
	})
}
