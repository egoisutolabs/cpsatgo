package cpsat

import "fmt"

// Status says how a solve ended.
type Status int

const (
	Unknown    Status = iota // stopped early with no answer
	Optimal                  // the answer is proven to have the best total
	Feasible                 // stopped early with an answer that may not be the best
	Infeasible               // proven that no answer exists
)

func (s Status) String() string {
	switch s {
	case Unknown:
		return "Unknown"
	case Optimal:
		return "Optimal"
	case Feasible:
		return "Feasible"
	case Infeasible:
		return "Infeasible"
	}
	return fmt.Sprintf("Status(%d)", int(s))
}

// Result is what a solve found. It does not change if the model does.
type Result struct {
	model  *Model
	status Status
	values []int64 // nil when there is no answer
	total  int64
	bound  int64
	steps  float64
}

// Status says how the solve ended. Only [Optimal] and [Feasible] have an
// answer. Without [Model.Minimize] or [Model.Maximize], any answer is Optimal.
func (r *Result) Status() Status { return r.status }

// Value returns the value of v in the answer. ok is false if there is no
// answer, or if v is not a variable of the model that was solved.
func (r *Result) Value(v Var) (value int64, ok bool) {
	if v.model != r.model || int(v.index) >= len(r.values) {
		return 0, false
	}
	return r.values[v.index], true
}

// Total returns the total of the answer, or 0 if there is no answer.
func (r *Result) Total() int64 { return r.total }

// Bound returns a total that no answer can be lower than, or higher than after
// [Model.Maximize]. It equals Total when the status is [Optimal]. ok is false if
// there is no answer, because CP-SAT may then have stopped before it worked out
// a bound.
func (r *Result) Bound() (bound int64, ok bool) { return r.bound, r.values != nil }

// Steps returns how much work the solve took, in the same unit as
// Options.StepLimit. It can be a little over that limit, and far over it with
// several workers. A trivial model can take 0. Do not compare it between
// versions of OR-Tools.
func (r *Result) Steps() float64 { return r.steps }
