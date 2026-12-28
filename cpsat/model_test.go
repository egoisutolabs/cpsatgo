package cpsat_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"strings"
	"testing"

	"github.com/egoisutolabs/cpsatgo/cpsat"
)

func solve(t *testing.T, m *cpsat.Model, o cpsat.Options) *cpsat.Result {
	t.Helper()
	r, err := m.Solve(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func wantInvalid(t *testing.T, m *cpsat.Model, reason string) {
	t.Helper()
	r, err := m.Solve(context.Background(), cpsat.Options{})
	var invalid *cpsat.InvalidModelError
	if !errors.As(err, &invalid) || r != nil {
		t.Fatalf("got %v, %v; want an InvalidModelError", r, err)
	}
	if !strings.Contains(invalid.Reason, reason) {
		t.Errorf("reason %q does not mention %q", invalid.Reason, reason)
	}
}

func TestVariableTwiceInSum(t *testing.T) {
	m := cpsat.NewModel()
	x, y := m.AddInt(0, 100), m.AddInt(0, 100)
	m.AddAtLeast([]cpsat.Term{x.Times(1), x.Times(1), y.Times(1)}, 7)
	m.Minimize([]cpsat.Term{x.Times(3), y.Times(5)})
	r := solve(t, m, cpsat.DefaultOptions())
	if value, ok := r.Value(x); r.Status() != cpsat.Optimal || r.Total() != 12 || value != 4 || !ok {
		t.Fatalf("%v total %d, x = %d %v", r.Status(), r.Total(), value, ok)
	}
	if bound, ok := r.Bound(); bound != 12 || !ok {
		t.Errorf("bound %d %v", bound, ok)
	}
}

func TestAtMost(t *testing.T) {
	m := cpsat.NewModel()
	x, y := m.AddInt(-5, 50), m.AddInt(-5, 50)
	m.AddAtMost([]cpsat.Term{x.Times(2), y.Times(1)}, 11)
	m.Minimize([]cpsat.Term{x.Times(-3), y.Times(-1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != -19 { // x = 8, y = -5
		t.Fatal(r.Status(), r.Total())
	}
}

func TestAtMostOne(t *testing.T) {
	m := cpsat.NewModel()
	a, b, c := m.AddBool(), m.AddInt(0, 1), m.AddBool()
	m.AddAtMostOne(a, b, c)
	m.Minimize([]cpsat.Term{a.Times(-2), b.Times(-3), c.Times(-1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != -3 {
		t.Fatal(r.Status(), r.Total())
	}
}

func TestExactlyOne(t *testing.T) {
	for _, c := range []struct {
		costs  [3]int64
		chosen int
	}{
		{[3]int64{5, 3, 4}, 1},   // choosing none would cost 0
		{[3]int64{-5, -3, 4}, 0}, // choosing two would cost -8
	} {
		m := cpsat.NewModel()
		vars, total := make([]cpsat.Var, 3), make([]cpsat.Term, 3)
		for i, cost := range c.costs {
			vars[i] = m.AddBool()
			total[i] = vars[i].Times(cost)
		}
		m.AddExactlyOne(vars...)
		m.Minimize(total)
		r := solve(t, m, cpsat.Options{})
		if r.Status() != cpsat.Optimal || r.Total() != c.costs[c.chosen] {
			t.Errorf("costs %v: %v %d", c.costs, r.Status(), r.Total())
		}
		for i, v := range vars {
			if value, _ := r.Value(v); (value == 1) != (i == c.chosen) {
				t.Errorf("costs %v: choice %d is %d", c.costs, i, value)
			}
		}
	}

	m := cpsat.NewModel()
	m.AddExactlyOne()
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Infeasible {
		t.Errorf("no variables: %v, want Infeasible", r.Status())
	}
}

func TestOnlyIf(t *testing.T) {
	m := cpsat.NewModel()
	x, rush := m.AddInt(0, 100), m.AddBool()
	m.AddAtLeast([]cpsat.Term{x.Times(1)}, 20).OnlyIf(rush)
	m.Minimize([]cpsat.Term{x.Times(1), rush.Times(-10)})
	r := solve(t, m, cpsat.Options{})
	units, _ := r.Value(x)
	rushed, _ := r.Value(rush)
	if r.Status() != cpsat.Optimal || r.Total() != 0 || units != 0 || rushed != 0 {
		t.Fatalf("%v total %d, x = %d, rush = %d", r.Status(), r.Total(), units, rushed)
	}
}

func TestUnless(t *testing.T) {
	m := cpsat.NewModel()
	ship, open := m.AddInt(0, 40), m.AddBool()
	m.AddEqual([]cpsat.Term{ship.Times(1)}, 0).Unless(open)
	m.Minimize([]cpsat.Term{open.Times(10), ship.Times(-1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != -30 {
		t.Fatal(r.Status(), r.Total())
	}
}

// The sum must apply for exactly one of the eight ways to set three conditions,
// however the conditions are given.
func TestOnlyIfAndUnlessTogether(t *testing.T) {
	for name, limit := range map[string]func(c cpsat.Constraint, a, b, no cpsat.Var){
		"one call each":    func(c cpsat.Constraint, a, b, no cpsat.Var) { c.OnlyIf(a, b).Unless(no) },
		"a call for each":  func(c cpsat.Constraint, a, b, no cpsat.Var) { c.Unless(no).OnlyIf(a).OnlyIf(b) },
		"calls not joined": func(c cpsat.Constraint, a, b, no cpsat.Var) { c.OnlyIf(a); c.Unless(no); c.OnlyIf(b) },
		"some repeated":    func(c cpsat.Constraint, a, b, no cpsat.Var) { c.OnlyIf(a, a, b).OnlyIf().Unless(no, no) },
	} {
		for bits := range int64(8) {
			m := cpsat.NewModel()
			x, a, b, no := m.AddInt(0, 9), m.AddBool(), m.AddBool(), m.AddBool()
			for i, v := range []cpsat.Var{a, b, no} {
				m.AddEqual([]cpsat.Term{v.Times(1)}, bits>>i&1)
			}
			limit(m.AddAtLeast([]cpsat.Term{x.Times(1)}, 5), a, b, no)
			m.Minimize([]cpsat.Term{x.Times(1)})
			want := int64(0)
			if bits == 0b011 { // a and b are 1, no is 0
				want = 5
			}
			if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != want {
				t.Errorf("%s, conditions %03b: %v %d, want %d", name, bits, r.Status(), r.Total(), want)
			}
		}
	}
}

// OnlyIf and Unless must not hide or replace the mistake that came before them.
func TestOnlyIfAfterBadCall(t *testing.T) {
	foreign := cpsat.NewModel().AddBool()
	m := cpsat.NewModel()
	m.AddAtLeast([]cpsat.Term{foreign.Times(1)}, 1).OnlyIf(foreign).Unless(foreign)
	wantInvalid(t, m, "AddAtLeast ")

	var none cpsat.Constraint
	none.OnlyIf(foreign).Unless(foreign) // must not panic
}

func TestEmptySums(t *testing.T) {
	m := cpsat.NewModel()
	m.AddEqual(nil, 0)
	m.Minimize(nil)
	r := solve(t, m, cpsat.Options{})
	if bound, ok := r.Bound(); r.Status() != cpsat.Optimal || r.Total() != 0 || bound != 0 || !ok {
		t.Errorf("empty sum = 0: %v, total %d, bound %d %v", r.Status(), r.Total(), bound, ok)
	}

	m = cpsat.NewModel()
	v := m.AddBool()
	m.AddEqual(nil, 1)
	r = solve(t, m, cpsat.Options{})
	_, hasValue := r.Value(v)
	_, hasBound := r.Bound()
	if r.Status() != cpsat.Infeasible || hasValue || hasBound {
		t.Errorf("empty sum = 1: %v, value %v, bound %v", r.Status(), hasValue, hasBound)
	}
}

func TestZeroModel(t *testing.T) {
	var m cpsat.Model
	x := m.AddInt(3, 9)
	m.SuggestValue(x, 5)
	m.Minimize([]cpsat.Term{x.Times(2)})
	if r := solve(t, &m, cpsat.Options{}); r.Total() != 6 {
		t.Fatal(r.Status(), r.Total())
	}
}

func TestMinimizeAgain(t *testing.T) {
	m := cpsat.NewModel()
	x := m.AddInt(3, 9)
	m.Minimize([]cpsat.Term{x.Times(1)})
	m.Minimize([]cpsat.Term{x.Times(-1)})
	if r := solve(t, m, cpsat.Options{}); r.Total() != -9 {
		t.Fatal(r.Total())
	}
}

func TestMaximize(t *testing.T) {
	m := cpsat.NewModel()
	x, y := m.AddInt(0, 1000), m.AddInt(0, 1000)
	m.AddAtMost([]cpsat.Term{x.Times(2), y.Times(1)}, 100)
	m.AddAtMost([]cpsat.Term{x.Times(1), y.Times(2)}, 80)
	terms := []cpsat.Term{x.Times(3), y.Times(4)}
	m.Maximize(terms)
	r := solve(t, m, cpsat.Options{})
	bound, ok := r.Bound()
	if r.Status() != cpsat.Optimal || r.Total() != 200 || bound != 200 || !ok {
		t.Errorf("%v, total %d, bound %d %v; want Optimal, 200, 200", r.Status(), r.Total(), bound, ok)
	}
	xValue, _ := r.Value(x)
	yValue, _ := r.Value(y)
	if xValue != 40 || yValue != 20 {
		t.Errorf("x = %d, y = %d; want 40 and 20", xValue, yValue)
	}
	if terms[0] != x.Times(3) || terms[1] != y.Times(4) {
		t.Errorf("the caller's terms are now %v", terms)
	}
}

func TestMaximizeSmallestInt64(t *testing.T) {
	m := cpsat.NewModel()
	x := m.AddInt(0, 1)
	m.Maximize([]cpsat.Term{x.Times(1), x.Times(math.MinInt64)})
	m.Maximize([]cpsat.Term{x.Times(1)}) // does not undo the mistake
	wantInvalid(t, m, "Maximize ")

	m = cpsat.NewModel()
	m.Minimize([]cpsat.Term{m.AddInt(0, 1).Times(math.MinInt64)})
	wantInvalid(t, m, "overflow") // CP-SAT's own reason, as before

	m = cpsat.NewModel()
	x = m.AddInt(0, 1)
	m.Maximize([]cpsat.Term{x.Times(math.MinInt64/2 + 1)}) // CP-SAT's own limit
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 0 {
		t.Error(r.Status(), r.Total())
	}
}

// The last call decides the total and its direction.
func TestMinimizeAndMaximize(t *testing.T) {
	m := cpsat.NewModel()
	x := m.AddInt(3, 9)
	twice, thrice := []cpsat.Term{x.Times(2)}, []cpsat.Term{x.Times(3)}
	for i, c := range []struct {
		set   func([]cpsat.Term)
		terms []cpsat.Term
		want  int64
	}{
		{m.Minimize, twice, 6}, {m.Maximize, twice, 18}, {m.Maximize, thrice, 27}, {m.Minimize, thrice, 9}, {m.Maximize, nil, 0},
	} {
		c.set(c.terms)
		r := solve(t, m, cpsat.Options{})
		if bound, ok := r.Bound(); r.Status() != cpsat.Optimal || r.Total() != c.want || bound != c.want || !ok {
			t.Errorf("call %d: %v, total %d, bound %d %v; want %d", i, r.Status(), r.Total(), bound, ok, c.want)
		}
	}
}

func TestInvalidModel(t *testing.T) {
	for name, c := range map[string]struct {
		reason string
		build  func(m *cpsat.Model)
	}{
		"at most one, not 0 or 1": {"at_most_one", func(m *cpsat.Model) { m.AddAtMostOne(m.AddInt(0, 9), m.AddBool()) }},
		"exactly one, not 0 or 1": {"exactly_one", func(m *cpsat.Model) { m.AddExactlyOne(m.AddInt(0, 9), m.AddBool()) }},
		"only if, not 0 or 1":     {"enforcement literal", func(m *cpsat.Model) { m.AddEqual(nil, 0).OnlyIf(m.AddInt(0, 9)) }},
		"unless, not 0 or 1":      {"enforcement literal", func(m *cpsat.Model) { m.AddEqual(nil, 0).Unless(m.AddInt(0, 9)) }},
		"limits reversed":         {"domain", func(m *cpsat.Model) { m.AddInt(5, 2) }},
		"largest int64":           {"domain", func(m *cpsat.Model) { m.AddInt(0, math.MaxInt64) }},
		"smallest int64":          {"domain", func(m *cpsat.Model) { m.AddInt(math.MinInt64, 0) }},
		"length below 0": {"below 0", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: -2})
		}},
		"amount below 0": {"Demand", func(m *cpsat.Model) {
			m.AddCapacity(4, cpsat.Use{Task: cpsat.Task{Start: m.AddInt(0, 20), Length: 3}, Amount: -1})
		}},
		"optional amount below 0": {"Demand", func(m *cpsat.Model) {
			task := cpsat.Task{Start: m.AddInt(0, 20), Length: 3, OnlyIf: []cpsat.Var{m.AddBool()}}
			m.AddCapacity(4, cpsat.Use{Task: task, Amount: -1})
		}},
		"length of a use below 0": {"AddCapacity ", func(m *cpsat.Model) {
			m.AddCapacity(4, cpsat.Use{Task: cpsat.Task{Start: m.AddInt(0, 20), Length: -2}, Amount: 1})
		}},
		"largest capacity": {"overflow", func(m *cpsat.Model) { m.AddCapacity(math.MaxInt64) }},
		"amounts could overflow": {"overflow", func(m *cpsat.Model) {
			use := cpsat.Use{Task: cpsat.Task{Start: m.AddInt(0, 20), Length: 3}, Amount: math.MaxInt64}
			m.AddCapacity(4, use, use)
		}},
		"side below 0": {"AddNoOverlap2D ", func(m *cpsat.Model) {
			start := m.AddInt(0, 20)
			m.AddNoOverlap2D(cpsat.Box{X: cpsat.Task{Start: start, Length: 2}, Y: cpsat.Task{Start: start, Length: -2}})
		}},
		"flexible length below 0": {"below 0", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), LengthVar: m.AddInt(-1, 5)})
		}},
		"optional length below 0": {"below 0", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: -2, OnlyIf: []cpsat.Var{m.AddBool()}})
		}},
		"end could overflow": {"overflow", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: math.MaxInt64})
		}},
		"optional end could overflow": {"overflow", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: math.MaxInt64, OnlyIf: []cpsat.Var{m.AddBool()}})
		}},
		"task only if, not 0 or 1": {"enforcement literal", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: 3, OnlyIf: []cpsat.Var{m.AddInt(0, 9)}})
		}},
		"flexible end could overflow": {"end of a task", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 1<<62-1), LengthVar: m.AddInt(0, 1<<62-1)})
		}},
		"flexible end overflows int64": {"var #0 ", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, math.MaxInt64), LengthVar: m.AddInt(0, 5)})
		}},
		"both lengths": {"both", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: 3, LengthVar: m.AddInt(0, 5)})
		}},
		"sum could overflow": {"overflow", func(m *cpsat.Model) {
			m.AddAtMost([]cpsat.Term{m.AddInt(0, 1<<40).Times(1 << 40)}, 5)
		}},
		"total could overflow": {"overflow", func(m *cpsat.Model) {
			m.Minimize([]cpsat.Term{m.AddInt(0, 1<<40).Times(1 << 40)})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			m := cpsat.NewModel()
			c.build(m)
			wantInvalid(t, m, c.reason)
		})
	}
}

func TestVariableFromAnotherModel(t *testing.T) {
	other := cpsat.NewModel()
	foreign := other.AddBool()
	for name, v := range map[string]cpsat.Var{"another model": foreign, "zero Var": {}} {
		for call, use := range map[string]func(m *cpsat.Model){
			"AddEqual":      func(m *cpsat.Model) { m.AddEqual([]cpsat.Term{v.Times(1)}, 1) },
			"AddAtLeast":    func(m *cpsat.Model) { m.AddAtLeast([]cpsat.Term{v.Times(1)}, 1) },
			"AddAtMost":     func(m *cpsat.Model) { m.AddAtMost([]cpsat.Term{v.Times(1)}, 1) },
			"AddAtMostOne":  func(m *cpsat.Model) { m.AddAtMostOne(v) },
			"AddExactlyOne": func(m *cpsat.Model) { m.AddExactlyOne(m.AddBool(), v) },
			"OnlyIf":        func(m *cpsat.Model) { m.AddEqual(nil, 0).OnlyIf(m.AddBool(), v) },
			"Unless":        func(m *cpsat.Model) { m.AddEqual(nil, 0).Unless(m.AddBool(), v) },
			"Minimize":      func(m *cpsat.Model) { m.Minimize([]cpsat.Term{v.Times(1)}) },
			"Maximize":      func(m *cpsat.Model) { m.Maximize([]cpsat.Term{v.Times(1)}) },
			"SuggestValue":  func(m *cpsat.Model) { m.SuggestValue(v, 1) },
			"AddNoOverlap":  func(m *cpsat.Model) { m.AddNoOverlap(cpsat.Task{Start: v, Length: 1}) },
			"Name":          func(m *cpsat.Model) { m.Name(v, "boxes") },
			"AddNoOverlap2D": func(m *cpsat.Model) {
				fine := cpsat.Task{Start: m.AddInt(0, 9), Length: 1}
				m.AddNoOverlap2D(cpsat.Box{X: fine, Y: fine}, cpsat.Box{X: fine, Y: cpsat.Task{Start: v, Length: 1}})
			},
			"AddCapacity": func(m *cpsat.Model) { m.AddCapacity(1, cpsat.Use{Task: cpsat.Task{Start: v, Length: 1}}) },
		} {
			t.Run(name+"/"+call, func(t *testing.T) {
				m := cpsat.NewModel()
				m.AddBool()
				use(m)
				m.AddEqual([]cpsat.Term{foreign.Times(1)}, 1) // the first bad call is the one reported
				wantInvalid(t, m, call+" ")
			})
		}
	}

	m := cpsat.NewModel()
	m.AddBool()
	r := solve(t, m, cpsat.Options{})
	later := m.AddBool()
	for name, v := range map[string]cpsat.Var{"another model": foreign, "zero Var": {}, "added after the solve": later} {
		if _, ok := r.Value(v); ok {
			t.Errorf("Value has a value for a variable from: %s", name)
		}
	}
}

func TestNames(t *testing.T) {
	m := cpsat.NewModel()
	v := m.AddInt(5, 2)
	m.Name(v, "crates")
	m.Name(v, "boxes") // replaces the first
	wantInvalid(t, m, `name: "boxes"`)

	for _, name := range []string{"\xff", "box\xc3"} {
		m = cpsat.NewModel()
		m.Name(m.AddBool(), name)
		m.AddEqual([]cpsat.Term{v.Times(1)}, 1) // the first bad call is the one reported
		wantInvalid(t, m, "UTF-8")
	}
}

func TestNamesDoNotChangeAnswers(t *testing.T) {
	var unnamed string
	for kind, name := range []func(i int) string{
		nil,
		func(i int) string { return fmt.Sprint("choice ", 1000-i) },
		func(int) string { return "été \"\n\x00" }, // the same for every variable
	} {
		m, vars := hardModel()
		for i, v := range vars {
			if name != nil {
				m.Name(v, name(i))
			}
		}
		r := solve(t, m, cpsat.Options{StepLimit: 0.1})
		got := fmt.Sprint(answer(r, vars), " in ", r.Steps())
		if name == nil {
			unnamed = got
		} else if r.Status() != cpsat.Feasible || got != unnamed {
			t.Errorf("names of kind %d:\n%s\nwithout names:\n%s", kind, got, unnamed)
		}
	}
}

// The spacing of the text changes from build to build, so look only for parts.
func TestPrintedNames(t *testing.T) {
	m := cpsat.NewModel()
	boxes, open, cut := m.AddInt(0, 41), m.AddBool(), m.AddInt(0, 52)
	m.Name(boxes, "boxes")
	m.Name(open, "été")
	m.Name(cut, "cut")
	m.AddAtLeast([]cpsat.Term{boxes.Times(17)}, 23).OnlyIf(open)
	m.AddAtMostOne(open)
	m.AddExactlyOne(open)
	m.AddNoOverlap(cpsat.Task{Start: cut, Length: 36})
	m.SuggestValue(cut, 48)
	m.Minimize([]cpsat.Term{boxes.Times(19)})
	text := fmt.Sprint(m)
	for _, part := range []string{
		`"boxes"`, `"été"`, `"cut"`, "linear", "enforcement_literal", "at_most_one", "exactly_one",
		"interval", "no_overlap", "solution_hint", "objective", "41", "52", "17", "23", "36", "48", "19",
	} {
		if !strings.Contains(text, part) {
			t.Errorf("no %s in:\n%s", part, text)
		}
	}

	var empty cpsat.Model
	if text := empty.String(); text != "" {
		t.Errorf("an empty model prints %q", text)
	}
}

func TestSuggestValue(t *testing.T) {
	for name, values := range map[string][]int64{
		"in range": {4}, "above": {999}, "below": {-999}, "twice": {1, 2},
		"largest int64": {math.MaxInt64}, "smallest int64": {math.MinInt64},
	} {
		m := cpsat.NewModel()
		x, y := m.AddInt(0, 10), m.AddInt(0, 10)
		m.AddAtLeast([]cpsat.Term{x.Times(1), y.Times(1)}, 3)
		m.Minimize([]cpsat.Term{x.Times(2), y.Times(3)})
		for _, value := range values {
			m.SuggestValue(x, value)
			m.SuggestValue(y, value)
		}
		if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 6 {
			t.Errorf("%s: %v %d", name, r.Status(), r.Total())
		}
	}
}

// CP-SAT ends the whole program when a check inside it fails, so throw extreme
// numbers at it. Reaching the end is the test.
func TestExtremeNumbers(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	extremes := []int64{math.MinInt64, math.MinInt64 + 1, -1 << 62, -1<<62 + 1, -1 << 40, -1, 0, 1, 2, 1 << 40, 1<<62 - 1, 1 << 62, math.MaxInt64 - 1, math.MaxInt64}
	pick := func() int64 {
		if r.Intn(2) == 0 {
			return int64(r.Intn(21) - 10)
		}
		return extremes[r.Intn(len(extremes))]
	}
	solved, rejected := 0, 0
	for range 4000 {
		m := cpsat.NewModel()
		var vars []cpsat.Var
		for range r.Intn(4) + 1 {
			a, b := pick(), pick()
			vars = append(vars, m.AddInt(min(a, b), max(a, b)))
		}
		choice := m.AddBool()
		vars = append(vars, choice)
		limit := func(c cpsat.Constraint) {
			switch r.Intn(4) {
			case 0:
				c.OnlyIf(choice)
			case 1:
				c.Unless(choice)
			case 2:
				c.OnlyIf(choice).Unless(vars[r.Intn(len(vars))])
			}
		}
		sum := func() (terms []cpsat.Term) {
			for range r.Intn(4) {
				terms = append(terms, vars[r.Intn(len(vars))].Times(pick()))
			}
			return terms
		}
		for range r.Intn(3) {
			switch r.Intn(6) {
			case 0:
				limit(m.AddEqual(sum(), pick()))
			case 1:
				limit(m.AddAtLeast(sum(), pick()))
			case 2:
				limit(m.AddAtMost(sum(), pick()))
			case 3:
				m.AddAtMostOne(vars[r.Intn(len(vars))], vars[r.Intn(len(vars))])
			case 4:
				m.AddExactlyOne(vars[r.Intn(len(vars))], vars[r.Intn(len(vars))])
			case 5:
				var tasks []cpsat.Task
				for range r.Intn(4) {
					task := cpsat.Task{Start: vars[r.Intn(len(vars))]}
					if r.Intn(2) == 0 {
						task.Length = pick()
					} else {
						task.LengthVar = vars[r.Intn(len(vars))]
					}
					switch r.Intn(4) {
					case 0:
						task.OnlyIf = []cpsat.Var{choice}
					case 1:
						task.OnlyIf = []cpsat.Var{choice, vars[r.Intn(len(vars))]}
					}
					tasks = append(tasks, task)
				}
				switch r.Intn(3) {
				case 0:
					m.AddNoOverlap(tasks...)
				case 1:
					var uses []cpsat.Use
					for _, task := range tasks {
						uses = append(uses, cpsat.Use{Task: task, Amount: pick()})
					}
					m.AddCapacity(pick(), uses...)
				case 2:
					var boxes []cpsat.Box
					for i, task := range tasks {
						boxes = append(boxes, cpsat.Box{X: task, Y: tasks[len(tasks)-1-i]})
					}
					m.AddNoOverlap2D(boxes...)
				}
			}
		}
		sign := int64(1) // -1 when a higher total is better
		switch r.Intn(4) {
		case 0:
			m.Minimize(sum())
		case 1:
			m.Maximize(sum())
			sign = -1
		}
		m.SuggestValue(vars[0], pick())
		result, err := m.Solve(context.Background(), cpsat.Options{StepLimit: 0.05})
		var invalid *cpsat.InvalidModelError
		switch {
		case errors.As(err, &invalid) && invalid.Reason != "":
			rejected++
		case err != nil:
			t.Fatal(err)
		default:
			solved++
			if bound, ok := result.Bound(); ok && sign*bound > sign*result.Total() {
				t.Fatalf("bound %d is worse than total %d", bound, result.Total())
			}
		}
	}
	if solved < 100 || rejected < 100 {
		t.Errorf("solved %d and rejected %d: too few of one to mean much", solved, rejected)
	}
}

func TestNoOverlap(t *testing.T) {
	for name, c := range map[string]struct {
		most    int64 // the latest start
		lengths []int64
		status  cpsat.Status
		starts  []int64
	}{
		"back to back":              {20, []int64{3, 2, 4}, cpsat.Optimal, []int64{2, 0, 5}},
		"no room":                   {4, []int64{3, 2, 4}, cpsat.Infeasible, nil},
		"one task":                  {20, []int64{3}, cpsat.Optimal, []int64{0}},
		"no tasks":                  {20, nil, cpsat.Optimal, nil},
		"length 0 where one starts": {0, []int64{3, 0}, cpsat.Optimal, []int64{0, 0}},
		"lengths 0 at one moment":   {0, []int64{0, 0}, cpsat.Optimal, []int64{0, 0}},
	} {
		t.Run(name, func(t *testing.T) {
			m := cpsat.NewModel()
			m.AddAtMost(nil, 0) // so that the tasks are not the first constraints
			var tasks []cpsat.Task
			var sum []cpsat.Term
			var total int64
			for i, length := range c.lengths {
				start := m.AddInt(0, c.most)
				tasks = append(tasks, cpsat.Task{Start: start, Length: length})
				sum = append(sum, start.Times(1))
				if c.starts != nil {
					total += c.starts[i]
				}
			}
			m.AddNoOverlap(tasks...)
			m.Minimize(sum)
			r := solve(t, m, cpsat.Options{})
			if r.Status() != c.status || r.Total() != total {
				t.Fatalf("%v %d, want %v %d", r.Status(), r.Total(), c.status, total)
			}
			for i, want := range c.starts {
				if got, ok := r.Value(tasks[i].Start); got != want || !ok {
					t.Errorf("task %d starts at %d %v, want %d", i, got, ok, want)
				}
			}
		})
	}
}

func TestNoOverlapLengthZeroInside(t *testing.T) {
	m := cpsat.NewModel()
	long, moment := m.AddInt(0, 0), m.AddInt(1, 9)
	m.AddNoOverlap(cpsat.Task{Start: long, Length: 5}, cpsat.Task{Start: moment, Length: 0})
	m.Minimize([]cpsat.Term{moment.Times(1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 5 {
		t.Fatal(r.Status(), r.Total())
	}
}

func TestNoOverlapTwice(t *testing.T) {
	m := cpsat.NewModel()
	a, b, c := m.AddInt(0, 20), m.AddInt(0, 20), m.AddInt(0, 20)
	m.AddNoOverlap(cpsat.Task{Start: a, Length: 3}, cpsat.Task{Start: b, Length: 2})
	m.AddNoOverlap(cpsat.Task{Start: b, Length: 2}, cpsat.Task{Start: c, Length: 4})
	m.Minimize([]cpsat.Term{a.Times(1), b.Times(1), c.Times(1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 4 { // a and c may overlap, so both can start at 2
		t.Fatal(r.Status(), r.Total())
	}
}

// Three jobs of length 3 each go on one of two machines.
func TestOptionalTasks(t *testing.T) {
	m := cpsat.NewModel()
	end := m.AddInt(0, 20)
	var onA, onB []cpsat.Task
	for range 3 {
		start, a, b := m.AddInt(0, 20), m.AddBool(), m.AddBool()
		m.AddEqual([]cpsat.Term{a.Times(1), b.Times(1)}, 1)
		m.AddAtLeast([]cpsat.Term{end.Times(1), start.Times(-1)}, 3)
		onA = append(onA, cpsat.Task{Start: start, Length: 3, OnlyIf: []cpsat.Var{a}})
		onB = append(onB, cpsat.Task{Start: start, Length: 3, OnlyIf: []cpsat.Var{b}})
	}
	m.AddNoOverlap(onA...)
	m.AddNoOverlap(onB...)
	m.Minimize([]cpsat.Term{end.Times(1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 6 {
		t.Fatal(r.Status(), r.Total())
	}
}

// The first task must count only when all three of its conditions are 1.
func TestOptionalTaskWithSeveralConditions(t *testing.T) {
	for bits := range int64(8) {
		m := cpsat.NewModel()
		conditions := []cpsat.Var{m.AddBool(), m.AddBool(), m.AddBool()}
		for i, v := range conditions {
			m.AddEqual([]cpsat.Term{v.Times(1)}, bits>>i&1)
		}
		long, other := m.AddInt(0, 0), m.AddInt(0, 9)
		m.AddNoOverlap(
			cpsat.Task{Start: long, Length: 5, OnlyIf: conditions},
			cpsat.Task{Start: other, Length: 1},
		)
		m.Minimize([]cpsat.Term{other.Times(1)})
		want := int64(0)
		if bits == 0b111 {
			want = 5
		}
		if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != want {
			t.Errorf("conditions %03b: %v %d, want %d", bits, r.Status(), r.Total(), want)
		}
	}
}

func TestOptionalTaskFromAnotherModel(t *testing.T) {
	for name, v := range map[string]cpsat.Var{"another model": cpsat.NewModel().AddBool(), "zero Var": {}} {
		t.Run(name, func(t *testing.T) {
			m := cpsat.NewModel()
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 9), Length: 1, OnlyIf: []cpsat.Var{m.AddBool(), v}})
			wantInvalid(t, m, "AddNoOverlap ")
		})
	}
}

// Two jobs share a machine and must both end by 7. The second takes 3, so the
// first can take up to 4.
func TestFlexibleLength(t *testing.T) {
	m := cpsat.NewModel()
	first, length, second := m.AddInt(0, 20), m.AddInt(2, 6), m.AddInt(0, 20)
	m.AddAtMost([]cpsat.Term{first.Times(1), length.Times(1)}, 7)
	m.AddAtMost([]cpsat.Term{second.Times(1)}, 4)
	m.AddNoOverlap(cpsat.Task{Start: first, LengthVar: length}, cpsat.Task{Start: second, Length: 3})
	m.Minimize([]cpsat.Term{length.Times(-1)})
	r := solve(t, m, cpsat.Options{})
	if value, ok := r.Value(length); r.Status() != cpsat.Optimal || r.Total() != -4 || value != 4 || !ok {
		t.Fatalf("%v total %d, length = %d %v", r.Status(), r.Total(), value, ok)
	}
}

// An ignored task must not limit its own start or length.
func TestFlexibleLengthOfOptionalTask(t *testing.T) {
	for on, want := range []int64{-29, -9} { // 20 + 9, or 0 + 9
		m := cpsat.NewModel()
		start, length, choice := m.AddInt(-5, 20), m.AddInt(0, 9), m.AddBool()
		m.AddEqual([]cpsat.Term{choice.Times(1)}, int64(on))
		m.AddNoOverlap(
			cpsat.Task{Start: start, LengthVar: length, OnlyIf: []cpsat.Var{choice}},
			cpsat.Task{Start: m.AddInt(9, 9), Length: 50},
		)
		m.Minimize([]cpsat.Term{start.Times(-1), length.Times(-1)})
		if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != want {
			t.Errorf("condition %d: %v %d, want %d", on, r.Status(), r.Total(), want)
		}
	}
}

func TestLengthFromAnotherModel(t *testing.T) {
	m := cpsat.NewModel()
	m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 9), LengthVar: cpsat.NewModel().AddInt(0, 5)})
	wantInvalid(t, m, "AddNoOverlap ")
}

func TestCapacity(t *testing.T) {
	for name, c := range map[string]struct {
		most    int64
		amounts []int64
		status  cpsat.Status
		end     int64
	}{
		"two at a time":       {4, []int64{2, 2, 2, 2}, cpsat.Optimal, 6},
		"different amounts":   {5, []int64{2, 3, 4}, cpsat.Optimal, 6},
		"one uses too much":   {4, []int64{5}, cpsat.Infeasible, 0},
		"using 0 never waits": {4, []int64{4, 0, 0}, cpsat.Optimal, 3},
		"no capacity":         {0, []int64{0, 0}, cpsat.Optimal, 3},
		"no uses":             {4, nil, cpsat.Optimal, 0},
		"capacity below 0":    {-1, nil, cpsat.Infeasible, 0},
		"more than enough":    {1 << 40, []int64{2, 2, 2, 2}, cpsat.Optimal, 3},
	} {
		t.Run(name, func(t *testing.T) {
			m := cpsat.NewModel()
			end := m.AddInt(0, 50)
			var uses []cpsat.Use
			for _, amount := range c.amounts {
				start := m.AddInt(0, 20)
				m.AddAtLeast([]cpsat.Term{end.Times(1), start.Times(-1)}, 3)
				uses = append(uses, cpsat.Use{Task: cpsat.Task{Start: start, Length: 3}, Amount: amount})
			}
			m.AddCapacity(c.most, uses...)
			m.Minimize([]cpsat.Term{end.Times(1)})
			if r := solve(t, m, cpsat.Options{}); r.Status() != c.status || r.Total() != c.end {
				t.Fatalf("%v %d, want %v %d", r.Status(), r.Total(), c.status, c.end)
			}
		})
	}
}

// Three boxes of 2 by 2 go in a strip that is 4 wide.
func TestBoxes(t *testing.T) {
	m := cpsat.NewModel()
	height := m.AddInt(0, 60)
	var boxes []cpsat.Box
	for range 3 {
		x, y := m.AddInt(0, 2), m.AddInt(0, 50)
		m.AddAtLeast([]cpsat.Term{height.Times(1), y.Times(-1)}, 2)
		boxes = append(boxes, cpsat.Box{X: cpsat.Task{Start: x, Length: 2}, Y: cpsat.Task{Start: y, Length: 2}})
	}
	m.AddNoOverlap2D(boxes...)
	m.Minimize([]cpsat.Term{height.Times(1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 4 {
		t.Fatal(r.Status(), r.Total())
	}
}

// Two boxes in fixed places. Swapping X and Y must not change the answer.
func TestBoxesInFixedPlaces(t *testing.T) {
	for name, c := range map[string]struct {
		a, b [4]int64 // left, bottom, width, height
		fit  bool
	}{
		"apart":                  {[4]int64{0, 0, 2, 2}, [4]int64{5, 5, 2, 2}, true},
		"touch at a side":        {[4]int64{0, 0, 2, 3}, [4]int64{2, 0, 2, 3}, true},
		"touch at a corner":      {[4]int64{0, 0, 2, 3}, [4]int64{2, 3, 2, 3}, true},
		"overlap":                {[4]int64{0, 0, 2, 3}, [4]int64{1, 2, 2, 3}, false},
		"overlap in X only":      {[4]int64{0, 0, 2, 3}, [4]int64{1, 3, 2, 3}, true},
		"one inside the other":   {[4]int64{0, 0, 9, 9}, [4]int64{4, 4, 1, 1}, false},
		"a side of 0 inside":     {[4]int64{0, 0, 9, 9}, [4]int64{4, 4, 0, 1}, false},
		"a side of 0 on an edge": {[4]int64{0, 0, 9, 9}, [4]int64{9, 4, 0, 1}, true},
	} {
		for _, swap := range []bool{false, true} {
			m := cpsat.NewModel()
			var boxes []cpsat.Box
			for _, box := range [][4]int64{c.a, c.b} {
				x := cpsat.Task{Start: m.AddInt(box[0], box[0]), Length: box[2]}
				y := cpsat.Task{Start: m.AddInt(box[1], box[1]), Length: box[3]}
				if swap {
					x, y = y, x
				}
				boxes = append(boxes, cpsat.Box{X: x, Y: y})
			}
			m.AddNoOverlap2D(boxes...)
			want := cpsat.Infeasible
			if c.fit {
				want = cpsat.Optimal
			}
			if r := solve(t, m, cpsat.Options{}); r.Status() != want {
				t.Errorf("%s, swapped %v: %v, want %v", name, swap, r.Status(), want)
			}
		}
	}
}

// A box counts only if the conditions of both its sides hold.
func TestOptionalBoxes(t *testing.T) {
	for bits := range int64(4) {
		m := cpsat.NewModel()
		a, b := m.AddBool(), m.AddBool()
		m.AddEqual([]cpsat.Term{a.Times(1)}, bits&1)
		m.AddEqual([]cpsat.Term{b.Times(1)}, bits>>1)
		zero := m.AddInt(0, 0)
		m.AddNoOverlap2D(
			cpsat.Box{
				X: cpsat.Task{Start: zero, Length: 2, OnlyIf: []cpsat.Var{a}},
				Y: cpsat.Task{Start: zero, Length: 2, OnlyIf: []cpsat.Var{b}},
			},
			cpsat.Box{X: cpsat.Task{Start: zero, Length: 2}, Y: cpsat.Task{Start: zero, Length: 2}},
		)
		want := cpsat.Optimal
		if bits == 0b11 {
			want = cpsat.Infeasible
		}
		if r := solve(t, m, cpsat.Options{}); r.Status() != want {
			t.Errorf("conditions %02b: %v, want %v", bits, r.Status(), want)
		}
	}
}

// CP-SAT 9.15 counts the first box even when the choice is 0, if only one side
// has the condition. The second box would then have to move to 2.
func TestOptionalBoxWithConditionOnOneSide(t *testing.T) {
	m := cpsat.NewModel()
	choice, corner, place := m.AddBool(), m.AddInt(0, 0), m.AddInt(0, 2)
	m.AddNoOverlap2D(
		cpsat.Box{
			X: cpsat.Task{Start: corner, Length: 3, OnlyIf: []cpsat.Var{choice}},
			Y: cpsat.Task{Start: corner, Length: 2},
		},
		cpsat.Box{X: cpsat.Task{Start: place, Length: 3}, Y: cpsat.Task{Start: place, Length: 3}},
	)
	m.Minimize([]cpsat.Term{choice.Times(-2), place.Times(2)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 0 {
		t.Fatal(r.Status(), r.Total())
	}
}

// The choice costs 1, so the first two boxes are ignored and y can be 0. CP-SAT
// 9.15 puts y at -1 if the model leaves out how each end follows from the rest.
func TestOptionalBoxesWithFlexibleLength(t *testing.T) {
	m := cpsat.NewModel()
	choice, zero, y := m.AddBool(), m.AddInt(0, 0), m.AddInt(-1, 0)
	only, tall := []cpsat.Var{choice}, m.AddInt(1, 1)
	m.AddNoOverlap2D(
		cpsat.Box{X: cpsat.Task{Start: m.AddInt(0, 3), OnlyIf: only}, Y: cpsat.Task{Start: y, LengthVar: tall}},
		cpsat.Box{X: cpsat.Task{Start: zero, Length: 3, OnlyIf: only}, Y: cpsat.Task{Start: y, LengthVar: tall}},
		cpsat.Box{X: cpsat.Task{Start: m.AddInt(1, 1), Length: 1}, Y: cpsat.Task{Start: zero, LengthVar: tall}},
	)
	m.Minimize([]cpsat.Term{choice.Times(1), y.Times(-2)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 0 {
		t.Fatal(r.Status(), r.Total())
	}
}
