// Package cpsat builds whole-number optimisation problems and solves them with
// CP-SAT, the constraint solver in Google's OR-Tools.
//
// Make a [Model], add variables and constraints to it, and call [Model.Solve].
// OR-Tools 9.15 must be installed; see the README.
package cpsat

import (
	"fmt"
	"math"
	"path"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/prototext"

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
// first bad call instead, with its file and line if this package finds the
// mistake and not CP-SAT. Several goroutines may solve the same model at once,
// but not while another goroutine is still changing it.
type Model struct {
	proto       cpmodel.CpModelProto
	suggestions map[int32]int // variable index to its place in proto.SolutionHint
	largeTimes  bool          // CP-SAT's cuts for tasks could overflow; see noteTimes
	firstBad    *InvalidModelError
}

// NewModel returns an empty model.
func NewModel() *Model { return &Model{} }

// AddInt adds a variable whose value is from least to most, both included. It is
// a mistake if least is above most. CP-SAT rejects limits outside about
// ±4.6 × 10¹⁸.
func (m *Model) AddInt(least, most int64) Var {
	if least > most {
		m.reject(fmt.Sprintf("AddInt was given limits in the wrong order, from %d to %d", least, most))
	}
	return m.addVar(least, most)
}

// addVar adds a variable with a domain in CP-SAT's form, which it does not check.
func (m *Model) addVar(domain ...int64) Var {
	m.proto.Variables = append(m.proto.Variables, &cpmodel.IntegerVariableProto{Domain: domain})
	return Var{model: m, index: int32(len(m.proto.Variables) - 1)}
}

// AddBool adds a variable that is 0 or 1.
func (m *Model) AddBool() Var { return m.AddInt(0, 1) }

// Name gives v a name to show in [Model.String] and in errors about v. Call it
// before v is used, or an error about that use may not show the name. It replaces
// any earlier name and does not change the answer. The name must be valid UTF-8,
// and several variables may share one.
func (m *Model) Name(v Var, name string) {
	if !m.owns("Name", v) {
		return
	}
	if !utf8.ValidString(name) { // it could not be sent to CP-SAT
		m.reject("Name was given a name that is not valid UTF-8")
		return
	}
	m.proto.Variables[v.index].Name = name
}

// String returns the model in CP-SAT's text form, for people to read. Variables
// and constraints are listed in the order that CP-SAT's errors count them,
// starting from 0. Do not parse or compare the text: its spacing can differ
// between two builds of the same program.
func (m *Model) String() string { return prototext.Format(&m.proto) }

// AddEqual requires the sum of terms to be exactly amount.
func (m *Model) AddEqual(terms []Term, amount int64) Constraint {
	return m.addSum("AddEqual", terms, amount, amount)
}

// AddAtLeast requires the sum of terms to be least or more.
func (m *Model) AddAtLeast(terms []Term, least int64) Constraint {
	return m.addSum("AddAtLeast", terms, least, math.MaxInt64)
}

// AddAtMost requires the sum of terms to be most or less.
func (m *Model) AddAtMost(terms []Term, most int64) Constraint {
	return m.addSum("AddAtMost", terms, math.MinInt64, most)
}

// Constraint is a sum that was added to a [Model]. It always applies, unless
// [Constraint.OnlyIf] or [Constraint.Unless] gives it conditions. With several
// conditions, from one call or from many, the sum applies only when all of them
// hold. When it does not apply, it is ignored.
type Constraint struct {
	model *Model
	proto *cpmodel.ConstraintProto // nil if the call that made it was bad
}

// OnlyIf makes the sum apply only if every condition is 1. Each must be limited
// to 0 and 1, as those from [Model.AddBool] are. It returns c, so that calls can
// be chained.
func (c Constraint) OnlyIf(conditions ...Var) Constraint {
	return c.when("OnlyIf", conditions, false)
}

// Unless makes the sum apply only if every condition is 0. Each must be limited
// to 0 and 1, as those from [Model.AddBool] are. It returns c, so that calls can
// be chained.
func (c Constraint) Unless(conditions ...Var) Constraint {
	return c.when("Unless", conditions, true)
}

func (c Constraint) when(call string, conditions []Var, negate bool) Constraint {
	if c.proto == nil {
		return c // Solve already reports the bad call
	}
	literals, ok := c.model.choices(call, conditions)
	if !ok {
		return c
	}
	if negate {
		for i, index := range literals {
			literals[i] = -index - 1 // CP-SAT's form of "is 0"
		}
	}
	c.proto.EnforcementLiteral = append(c.proto.EnforcementLiteral, literals...)
	return c
}

// AddAtMostOne allows no more than one of the variables to be 1. Each must be
// limited to 0 and 1, as those from [Model.AddBool] are.
func (m *Model) AddAtMostOne(bools ...Var) {
	if literals, ok := m.choices("AddAtMostOne", bools); ok {
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_AtMostOne{AtMostOne: &cpmodel.BoolArgumentProto{Literals: literals}},
		})
	}
}

// AddExactlyOne requires one of the variables to be 1 and the rest to be 0. Each
// must be limited to 0 and 1, as those from [Model.AddBool] are. With no
// variables, the model has no answer.
func (m *Model) AddExactlyOne(bools ...Var) {
	if literals, ok := m.choices("AddExactlyOne", bools); ok {
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_ExactlyOne{ExactlyOne: &cpmodel.BoolArgumentProto{Literals: literals}},
		})
	}
}

// Minimize sets the total to make as low as possible. It replaces the total of
// any earlier call to Minimize or [Model.Maximize]. Without a call to either,
// Solve looks for any answer.
func (m *Model) Minimize(terms []Term) {
	if vars, times, ok := m.split("Minimize", terms); ok {
		m.proto.Objective = &cpmodel.CpObjectiveProto{Vars: vars, Coeffs: times}
	}
}

// Maximize sets the total to make as high as possible. It replaces the total of
// any earlier call to Maximize or [Model.Minimize].
func (m *Model) Maximize(terms []Term) {
	vars, times, ok := m.split("Maximize", terms)
	if !ok {
		return
	}
	for i, n := range times { // CP-SAT can only minimize
		if n == math.MinInt64 {
			m.reject("Maximize was given a Times of math.MinInt64, which cannot be negated")
			return
		}
		times[i] = -n
	}
	// The factor of -1 marks them as negated, so that CP-SAT's log shows the real
	// totals.
	m.proto.Objective = &cpmodel.CpObjectiveProto{Vars: vars, Coeffs: times, ScalingFactor: -1}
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
	value = max(limits[0], min(value, limits[len(limits)-1]))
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

func (m *Model) addSum(call string, terms []Term, least, most int64) Constraint {
	vars, times, ok := m.split(call, terms)
	if !ok {
		return Constraint{}
	}
	c := &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_Linear{Linear: &cpmodel.LinearConstraintProto{
			Vars: vars, Coeffs: times, Domain: []int64{least, most},
		}},
	}
	m.proto.Constraints = append(m.proto.Constraints, c)
	return Constraint{model: m, proto: c}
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

// indexes returns the index of each variable, or ok == false if one is not from m.
func (m *Model) indexes(call string, vars []Var) (indexes []int32, ok bool) {
	indexes = make([]int32, len(vars))
	for i, v := range vars {
		if !m.owns(call, v) {
			return nil, false
		}
		indexes[i] = v.index
	}
	return indexes, true
}

// choices is indexes for variables that must also be limited to 0 and 1.
func (m *Model) choices(call string, vars []Var) (indexes []int32, ok bool) {
	indexes, ok = m.indexes(call, vars)
	if !ok {
		return nil, false
	}
	for _, v := range vars {
		if least, most := m.limits(v); least < 0 || most > 1 {
			m.reject(call + " was given " + m.describe(v) + ", but it needs one from 0 to 1")
			return nil, false
		}
	}
	return indexes, true
}

// owns reports whether v came from m, and records a bad call if not. CP-SAT
// sees only the index, so it would use the wrong variable without a word.
func (m *Model) owns(call string, v Var) bool {
	if v.model == m {
		return true
	}
	m.reject(call + " was given " + stranger(v))
	return false
}

// stranger describes a variable that is not from the model it was given to.
func stranger(v Var) string {
	if v.model == nil {
		return "a variable that was never set"
	}
	return "a variable from another model"
}

// describe returns the name of v, if it has one, and its limits.
func (m *Model) describe(v Var) string {
	name := "a variable"
	if given := m.proto.Variables[v.index].Name; given != "" {
		name = strconv.Quote(given)
	}
	least, most := m.limits(v)
	return fmt.Sprintf("%s from %d to %d", name, least, most)
}

// reject records a bad call for Solve to report, unless there already is one.
func (m *Model) reject(reason string) {
	if m.firstBad == nil {
		m.firstBad = &InvalidModelError{Reason: reason + caller()}
	}
}

// caller returns the line that called this package, such as " (main.go:24)". It
// returns "" for a call right in a go statement, which has no line of its own.
func caller() string {
	inside := reflect.TypeFor[Model]().PkgPath() + "."
	calls := make([]uintptr, 32) // far more than this package ever has
	frames := runtime.CallersFrames(calls[:runtime.Callers(1, calls)])
	for {
		frame, _ := frames.Next()
		switch {
		case strings.HasPrefix(frame.Function, inside):
			continue
		case frame.Function == "" || strings.HasPrefix(frame.Function, "runtime."):
			return ""
		}
		return fmt.Sprintf(" (%s:%d)", path.Base(frame.File), frame.Line)
	}
}

// Task is something that starts at Start and takes Length. It ends at
// Start + Length, and another task may start at that moment.
//
// With LengthVar, which is used instead of Length, the solver decides how long
// the task takes. Its limits cannot allow a length below 0.
//
// With OnlyIf, the task happens only if every condition is 1, and is ignored
// otherwise. Sums that use its Start still apply. Each condition must be limited
// to 0 and 1, as those from [Model.AddBool] are.
type Task struct {
	Start     Var
	Length    int64
	LengthVar Var
	OnlyIf    []Var
}

// AddNoOverlap keeps every two of the tasks from running at the same time. A
// task with a length of 0 cannot be inside another one. A length below 0 is a
// mistake, and so is a task with both a Length and a LengthVar.
func (m *Model) AddNoOverlap(tasks ...Task) {
	if !m.checkTasks("AddNoOverlap", tasks) {
		return
	}
	filled := 0.0
	for _, task := range tasks {
		_, length := m.lengths(task)
		filled += float64(length)
	}
	m.noteTimes(tasks, max(m.span(tasks), filled))
	intervals := m.addIntervals(tasks, 1)
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_NoOverlap{NoOverlap: &cpmodel.NoOverlapConstraintProto{Intervals: intervals}},
	})
}

// Use is a task and how much it uses while it runs, such as staff or cranes.
type Use struct {
	Task   Task
	Amount int64
}

// AddCapacity lets the tasks that run at the same time use no more than most in
// total. A task with an Amount or a length of 0 uses nothing. An Amount below 0 is
// a mistake. With most below 0, the model has no answer.
//
// It is a mistake if most times the time from the earliest start to the latest
// end is over 2⁶¹, or if the lengths times their amounts add up to more than
// that. Use larger units then, such as minutes instead of nanoseconds.
func (m *Model) AddCapacity(most int64, uses ...Use) {
	tasks, amounts := make([]Task, len(uses)), make([]*cpmodel.LinearExpressionProto, len(uses))
	for i, use := range uses {
		tasks[i], amounts[i] = use.Task, &cpmodel.LinearExpressionProto{Offset: use.Amount}
	}
	if !m.checkTasks("AddCapacity", tasks) {
		return
	}
	for _, use := range uses {
		if use.Amount < 0 {
			m.reject(fmt.Sprintf("AddCapacity was given an Amount of %d, which is below 0", use.Amount))
			return
		}
	}
	// Once every task left has length 1, CP-SAT 9.15 can count one that should be
	// ignored. Doubling every time avoids that and does not change the answer.
	scale := int64(1)
	for _, task := range tasks {
		if least, most := m.lengths(task); len(task.OnlyIf) > 0 && least <= 1 && most >= 1 {
			scale = 2
		}
	}
	filled := 0.0
	for i, task := range tasks {
		_, length := m.lengths(task)
		filled += float64(length) * float64(uses[i].Amount)
	}
	room := float64(most) * m.span(tasks)
	if !m.checkArea("AddCapacity", room, filled) {
		return
	}
	m.noteTimes(tasks, max(room, filled)*float64(scale*scale))
	intervals := m.addIntervals(tasks, scale)
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_Cumulative{Cumulative: &cpmodel.CumulativeConstraintProto{
			Capacity: &cpmodel.LinearExpressionProto{Offset: most}, Intervals: intervals, Demands: amounts,
		}},
	})
}

// Box is a rectangle. Its sides are tasks: X starts at the left edge and is as
// long as the box is wide, and Y does the same from the bottom edge.
type Box struct {
	X, Y Task
}

// AddNoOverlap2D keeps every two of the boxes from overlapping. They may touch.
// A box with a side of 0 cannot be inside another one. If X or Y has an OnlyIf,
// the box is ignored unless the conditions of both hold. The sides follow the
// same rules as the tasks of [Model.AddNoOverlap].
//
// It is a mistake if the area in which the boxes can be, or the sum of their own
// areas, is over 2⁶¹.
func (m *Model) AddNoOverlap2D(boxes ...Box) {
	sides := make([]Task, 2*len(boxes)) // every X, then every Y
	for i, box := range boxes {
		// CP-SAT 9.15 can give a wrong answer if X and Y have different conditions.
		conditions := slices.Concat(box.X.OnlyIf, box.Y.OnlyIf)
		box.X.OnlyIf, box.Y.OnlyIf = conditions, conditions
		sides[i], sides[len(boxes)+i] = box.X, box.Y
	}
	if !m.checkTasks("AddNoOverlap2D", sides) {
		return
	}
	filled := 0.0
	for _, box := range boxes {
		_, width := m.lengths(box.X)
		_, height := m.lengths(box.Y)
		filled += float64(width) * float64(height)
	}
	room := m.span(sides[:len(boxes)]) * m.span(sides[len(boxes):])
	if !m.checkArea("AddNoOverlap2D", room, filled) {
		return
	}
	// CP-SAT 9.15 can also give a wrong answer if some boxes are optional and a
	// side has a flexible length. Then those that do not count are moved to the
	// right of all others instead.
	if slices.ContainsFunc(sides, func(side Task) bool { return side.LengthVar != (Var{}) }) {
		last := int64(math.MinInt64) // the highest right edge that a box can have
		for _, box := range boxes {
			_, start := m.limits(box.X.Start)
			_, width := m.lengths(box.X)
			last = max(last, start+width)
		}
		for i := range boxes {
			if x, y := &sides[i], &sides[len(boxes)+i]; len(x.OnlyIf) > 0 {
				*x = m.moveUnless(*x, last)
				y.OnlyIf = nil
			}
		}
	}
	m.noteTimes(sides, max(room, filled))
	intervals := m.addIntervals(sides, 1)
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_NoOverlap_2D{NoOverlap_2D: &cpmodel.NoOverlap2DConstraintProto{
			XIntervals: intervals[:len(boxes)], YIntervals: intervals[len(boxes):],
		}},
	})
}

// moveUnless returns a task without conditions. It is the same as the one given
// if every condition of that is 1. If not, it starts at place and has length 0.
//
// It uses two hidden variables. They never have a choice, or SolveMany would
// count their values as different answers.
func (m *Model) moveUnless(task Task, place int64) Task {
	least, _ := m.limits(task.Start)
	_, most := m.lengths(task)
	start, length := m.addVar(least, place), m.addVar(0, most) // not AddInt, because place can overflow
	m.Name(start, "left edge of a box")
	m.Name(length, "width of a box")

	m.AddEqual([]Term{start.Times(1), task.Start.Times(-1)}, 0).OnlyIf(task.OnlyIf...)
	width := []Term{length.Times(1)}
	if task.LengthVar != (Var{}) { // then Length is 0
		width = append(width, task.LengthVar.Times(-1))
	}
	m.AddEqual(width, task.Length).OnlyIf(task.OnlyIf...)
	for _, condition := range task.OnlyIf {
		m.AddEqual([]Term{start.Times(1)}, place).Unless(condition)
		m.AddEqual([]Term{length.Times(1)}, 0).Unless(condition)
	}
	return Task{Start: start, LengthVar: length}
}

// checkTasks reports whether every task can be used, and records a bad call if
// not.
func (m *Model) checkTasks(call string, tasks []Task) bool {
	onlyIf := "Task.OnlyIf in " + call
	for _, task := range tasks {
		if _, ok := m.choices(onlyIf, task.OnlyIf); !ok || !m.owns(call, task.Start) {
			return false
		}
		if task.LengthVar != (Var{}) {
			if !m.owns(call, task.LengthVar) {
				return false
			}
			if task.Length != 0 {
				m.reject(call + " was given a task with both a Length and a LengthVar")
				return false
			}
		}
		if least, _ := m.lengths(task); least < 0 { // with OnlyIf, CP-SAT would only set a condition to 0
			m.reject(call + " was given a task whose length can be below 0")
			return false
		}
	}
	return true
}

// checkArea reports whether the room for some tasks, and the most that they can
// fill of it, are small enough. It records a bad call if not. CP-SAT 9.15 can end
// the whole program when one of them is just below 2⁶³, and AddCapacity may have
// to double them.
func (m *Model) checkArea(call string, room, filled float64) bool {
	if max(room, filled) <= 1<<61 {
		return true
	}
	m.reject(call + " was given numbers that are too large together. Use closer limits or larger units")
	return false
}

// span returns the time from the earliest start to the latest end of the tasks.
func (m *Model) span(tasks []Task) float64 {
	first, last := math.Inf(1), math.Inf(-1)
	for _, task := range tasks {
		least, most := m.limits(task.Start)
		_, length := m.lengths(task)
		first, last = min(first, float64(least)), max(last, float64(most)+float64(length))
	}
	return max(0, last-first)
}

// noteTimes records in largeTimes whether CP-SAT 9.15's cuts for these tasks could
// overflow. It adds up the end of each task times what the task fills, without a
// check, and a wrong sum can end the whole program or hide every answer. area is
// the most that the tasks can fill.
func (m *Model) noteTimes(tasks []Task, area float64) {
	farthest := 0.0 // from 0, because CP-SAT does not count from the first start
	for _, task := range tasks {
		least, most := m.limits(task.Start)
		_, length := m.lengths(task)
		farthest = max(farthest, -float64(least), float64(most)+float64(length))
	}
	m.largeTimes = m.largeTimes || area*farthest > 1<<62
}

// addIntervals adds CP-SAT's form of each task, with its times multiplied by
// scale, and returns their places in proto.Constraints.
func (m *Model) addIntervals(tasks []Task, scale int64) []int32 {
	intervals := make([]int32, len(tasks))
	for i, task := range tasks {
		times := []int64{scale}
		start := &cpmodel.LinearExpressionProto{Vars: []int32{task.Start.index}, Coeffs: times}
		size := &cpmodel.LinearExpressionProto{Offset: min(task.Length, math.MaxInt64/scale) * scale}
		end := &cpmodel.LinearExpressionProto{Vars: start.Vars, Coeffs: times, Offset: size.Offset}
		if task.LengthVar != (Var{}) {
			size = &cpmodel.LinearExpressionProto{Vars: []int32{task.LengthVar.index}, Coeffs: times}
			end = &cpmodel.LinearExpressionProto{Vars: []int32{m.addEnd(task).index}, Coeffs: times}
		}
		conditions := make([]int32, len(task.OnlyIf))
		for j, v := range task.OnlyIf {
			conditions[j] = v.index
		}
		intervals[i] = int32(len(m.proto.Constraints))
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			EnforcementLiteral: conditions,
			Constraint: &cpmodel.ConstraintProto_Interval{Interval: &cpmodel.IntervalConstraintProto{
				Start: start, Size: size, End: end,
			}},
		})
	}
	return intervals
}

// addEnd adds a hidden variable that is always the Start of task plus its
// LengthVar. CP-SAT does not connect the three itself, and the end of an
// interval can only have one variable. Its limits cannot overflow unless those of
// the other two are too large for CP-SAT, which then rejects the model.
func (m *Model) addEnd(task Task) Var {
	leastStart, mostStart := m.limits(task.Start)
	leastLength, mostLength := m.lengths(task)
	end := m.addVar(leastStart+leastLength, mostStart+mostLength)
	m.Name(end, "end of a task")
	m.AddEqual([]Term{task.Start.Times(1), task.LengthVar.Times(1), end.Times(-1)}, 0)
	return end
}

// limits returns the lowest and highest value that v can have.
func (m *Model) limits(v Var) (least, most int64) {
	domain := m.proto.Variables[v.index].Domain
	return domain[0], domain[len(domain)-1]
}

// lengths returns the lowest and highest length that task can have.
func (m *Model) lengths(task Task) (least, most int64) {
	if task.LengthVar != (Var{}) {
		return m.limits(task.LengthVar)
	}
	return task.Length, task.Length
}
