package cpsat_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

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

// wantValues solves m and checks the lowest total and some of the values.
func wantValues(t *testing.T, m *cpsat.Model, total int64, values map[cpsat.Var]int64) {
	t.Helper()
	r := solve(t, m, cpsat.Options{})
	if r.Status() != cpsat.Optimal || r.Total() != total {
		t.Errorf("%v %d, want %d", r.Status(), r.Total(), total)
	}
	for v, want := range values {
		if got, ok := r.Value(v); got != want || !ok {
			t.Errorf("a variable is %d %v, want %d", got, ok, want)
		}
	}
}

func wantInfeasible(t *testing.T, m *cpsat.Model, why string) {
	t.Helper()
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Infeasible {
		t.Errorf("%s: %v, want Infeasible", why, r.Status())
	}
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

func TestAllDifferent(t *testing.T) {
	m := cpsat.NewModel()
	a, b, c := m.AddInt(0, 2), m.AddInt(0, 2), m.AddInt(0, 2)
	m.AddAllDifferent(a, b, c)
	m.Minimize([]cpsat.Term{a.Times(1), b.Times(2), c.Times(3)})
	wantValues(t, m, 4, map[cpsat.Var]int64{a: 2, b: 1, c: 0})

	m = cpsat.NewModel()
	m.AddAllDifferent(m.AddInt(0, 1), m.AddInt(0, 1), m.AddInt(0, 1))
	wantInfeasible(t, m, "three variables and two values")

	m = cpsat.NewModel()
	x := m.AddInt(0, 9)
	m.AddAllDifferent(x, x)
	wantInfeasible(t, m, "one variable twice")

	m = cpsat.NewModel()
	x = m.AddInt(0, 9)
	m.AddAllDifferent()
	m.Minimize([]cpsat.Term{x.Times(1)})
	wantValues(t, m, 0, nil)
}

func TestCombinations(t *testing.T) {
	m := cpsat.NewModel()
	size, colour := m.AddInt(0, 5), m.AddInt(0, 5)
	m.AddAllowed([]cpsat.Var{size, colour}, []int64{1, 0}, []int64{2, 4}, []int64{3, 1})
	m.AddAtLeast([]cpsat.Term{size.Times(1)}, 2)
	m.Minimize([]cpsat.Term{colour.Times(1)})
	wantValues(t, m, 1, map[cpsat.Var]int64{size: 3})

	m = cpsat.NewModel()
	a, b := m.AddBool(), m.AddBool()
	m.AddForbidden([]cpsat.Var{a, b}, []int64{0, 0}, []int64{0, 1})
	m.Minimize([]cpsat.Term{a.Times(3), b.Times(1)})
	wantValues(t, m, 3, map[cpsat.Var]int64{a: 1, b: 0})

	m = cpsat.NewModel()
	m.AddAllowed([]cpsat.Var{m.AddBool()})
	wantInfeasible(t, m, "no rows allowed")

	m = cpsat.NewModel()
	a = m.AddBool()
	m.AddForbidden([]cpsat.Var{a})
	m.Minimize([]cpsat.Term{a.Times(1)})
	wantValues(t, m, 0, nil)
}

func TestRanges(t *testing.T) {
	m := cpsat.NewModel()
	x := m.AddIntFrom(cpsat.Range{Least: 0, Most: 0}, cpsat.Range{Least: 20, Most: 40})
	m.AddAtLeast([]cpsat.Term{x.Times(1)}, 1)
	m.Minimize([]cpsat.Term{x.Times(1)})
	wantValues(t, m, 20, nil)

	// Each of these is 0 to 3 and 7 to 9.
	for name, ranges := range map[string][]cpsat.Range{
		"sorted":      {{0, 3}, {7, 9}},
		"unsorted":    {{7, 9}, {0, 3}},
		"overlapping": {{0, 2}, {1, 3}, {7, 9}, {8, 8}},
		"touching":    {{2, 3}, {7, 7}, {0, 1}, {8, 9}},
		"repeated":    {{0, 3}, {0, 3}, {7, 9}, {7, 9}},
	} {
		var got []int64
		for value := range int64(12) {
			m := cpsat.NewModel()
			m.AddEqual([]cpsat.Term{m.AddIntFrom(ranges...).Times(1)}, value)
			if solve(t, m, cpsat.Options{}).Status() == cpsat.Optimal {
				got = append(got, value)
			}
		}
		if want := []int64{0, 1, 2, 3, 7, 8, 9}; !slices.Equal(got, want) {
			t.Errorf("%s: values %v, want %v", name, got, want)
		}
	}

	given := []cpsat.Range{{5, 6}, {1, 2}}
	cpsat.NewModel().AddIntFrom(given...)
	if given[0].Least != 5 {
		t.Error("the caller's ranges were changed")
	}
}

func TestLargestSmallest(t *testing.T) {
	m := cpsat.NewModel()
	a, b, top := m.AddInt(3, 3), m.AddInt(7, 7), m.AddInt(0, 100)
	m.AddLargest(top, a, b)
	m.Minimize([]cpsat.Term{top.Times(-1)})
	wantValues(t, m, -7, nil)

	m = cpsat.NewModel()
	a, b, low := m.AddInt(3, 3), m.AddInt(7, 7), m.AddInt(0, 100)
	m.AddSmallest(low, a, b)
	m.Minimize([]cpsat.Term{low.Times(1)})
	wantValues(t, m, 3, nil)

	m = cpsat.NewModel()
	m.AddLargest(m.AddInt(0, 9))
	wantInfeasible(t, m, "largest of nothing")

	m = cpsat.NewModel()
	m.AddSmallest(m.AddInt(0, 9))
	wantInfeasible(t, m, "smallest of nothing")
}

func TestProduct(t *testing.T) {
	m := cpsat.NewModel()
	x, y, p := m.AddInt(0, 9), m.AddInt(0, 9), m.AddInt(0, 81)
	m.AddEqual([]cpsat.Term{x.Times(1), y.Times(1)}, 10)
	m.AddProduct(p, x, y)
	m.Minimize([]cpsat.Term{p.Times(-1)})
	wantValues(t, m, -25, map[cpsat.Var]int64{x: 5, y: 5})

	m = cpsat.NewModel()
	p = m.AddInt(-1000, 1000)
	m.AddProduct(p, m.AddInt(3, 3), m.AddInt(4, 4), m.AddInt(5, 5))
	wantValues(t, m, 0, map[cpsat.Var]int64{p: 60})

	m = cpsat.NewModel()
	p = m.AddInt(-1000, 1000)
	m.AddProduct(p)
	wantValues(t, m, 0, map[cpsat.Var]int64{p: 1})

	m = cpsat.NewModel()
	x, p = m.AddInt(0, 9), m.AddInt(0, 1000)
	m.AddProduct(p, x, x)
	m.Minimize([]cpsat.Term{p.Times(-1)})
	wantValues(t, m, -81, map[cpsat.Var]int64{x: 9})
}

func TestDivide(t *testing.T) {
	for _, c := range []struct{ number, divisor, quotient, remainder int64 }{
		{7, 2, 3, 1}, {-7, 2, -3, -1}, {6, 3, 2, 0}, {0, 5, 0, 0},
	} {
		m := cpsat.NewModel()
		n, size := m.AddInt(c.number, c.number), m.AddInt(c.divisor, c.divisor)
		q, r := m.AddInt(-100, 100), m.AddInt(-100, 100)
		m.AddQuotient(q, n, size)
		m.AddRemainder(r, n, size)
		wantValues(t, m, 0, map[cpsat.Var]int64{q: c.quotient, r: c.remainder})
	}

	m := cpsat.NewModel()
	q := m.AddInt(-100, 100)
	m.AddQuotient(q, m.AddInt(7, 7), m.AddInt(-2, -2))
	wantValues(t, m, 0, map[cpsat.Var]int64{q: -3})
}

func TestLookup(t *testing.T) {
	m := cpsat.NewModel()
	price, at := m.AddInt(0, 100), m.AddInt(0, 9)
	m.AddLookup(price, at, m.AddInt(40, 40), m.AddInt(25, 25), m.AddInt(60, 60))
	m.Minimize([]cpsat.Term{price.Times(1)})
	wantValues(t, m, 25, map[cpsat.Var]int64{at: 1})

	m = cpsat.NewModel()
	m.AddLookup(m.AddInt(0, 100), m.AddInt(3, 9), m.AddInt(40, 40), m.AddInt(25, 25), m.AddInt(60, 60))
	wantInfeasible(t, m, "position 3 of 0 to 2")

	m = cpsat.NewModel()
	first := m.AddInt(0, 9)
	m.AddLookup(m.AddInt(4, 4), m.AddInt(0, 0), first, m.AddInt(0, 9))
	wantValues(t, m, 0, map[cpsat.Var]int64{first: 4})
}

func TestOdd(t *testing.T) {
	for choices, want := range map[int]int64{1: -1, 2: -1, 3: -3, 4: -3} {
		m := cpsat.NewModel()
		vars, total := make([]cpsat.Var, choices), make([]cpsat.Term, choices)
		for i := range vars {
			vars[i] = m.AddBool()
			total[i] = vars[i].Times(-1)
		}
		m.AddOdd(vars...)
		m.Minimize(total)
		wantValues(t, m, want, nil)
	}

	m := cpsat.NewModel()
	m.AddOdd()
	wantInfeasible(t, m, "no choices")

	m = cpsat.NewModel()
	a, b := m.AddBool(), m.AddBool()
	m.AddOdd(a, b, m.AddInt(1, 1)) // an even number, as the guide says
	m.Minimize([]cpsat.Term{a.Times(-3), b.Times(1)})
	wantValues(t, m, -2, map[cpsat.Var]int64{a: 1, b: 1})
}

// Every rule must allow exactly what the same check in Go allows, so compare the
// lowest total of small random models with a search through every answer.
func TestRulesMatchGo(t *testing.T) {
	r := rand.New(rand.NewSource(5))
	const least, most = -3, 4
	for name, rule := range map[string]struct {
		add    func(m *cpsat.Model, v []cpsat.Var)
		allows func(x [4]int64) bool
	}{
		"AddAllDifferent": {
			func(m *cpsat.Model, v []cpsat.Var) { m.AddAllDifferent(v...) },
			func(x [4]int64) bool {
				return x[0] != x[1] && x[0] != x[2] && x[0] != x[3] && x[1] != x[2] && x[1] != x[3] && x[2] != x[3]
			},
		},
		"AddAllowed": {
			func(m *cpsat.Model, v []cpsat.Var) { m.AddAllowed(v[:2], []int64{-1, 2}, []int64{3, 0}, []int64{4, 4}) },
			func(x [4]int64) bool {
				return x[0] == -1 && x[1] == 2 || x[0] == 3 && x[1] == 0 || x[0] == 4 && x[1] == 4
			},
		},
		"AddForbidden": {
			func(m *cpsat.Model, v []cpsat.Var) {
				m.AddForbidden(v[:2], []int64{-3, -3}, []int64{4, 4}, []int64{-3, 4})
			},
			func(x [4]int64) bool {
				return !(x[0] == -3 && x[1] == -3 || x[0] == 4 && x[1] == 4 || x[0] == -3 && x[1] == 4)
			},
		},
		"AddLargest": {
			func(m *cpsat.Model, v []cpsat.Var) { m.AddLargest(v[0], v[1:]...) },
			func(x [4]int64) bool { return x[0] == max(x[1], x[2], x[3]) },
		},
		"AddSmallest": {
			func(m *cpsat.Model, v []cpsat.Var) { m.AddSmallest(v[0], v[1:]...) },
			func(x [4]int64) bool { return x[0] == min(x[1], x[2], x[3]) },
		},
		"AddProduct": {
			func(m *cpsat.Model, v []cpsat.Var) { m.AddProduct(v[0], v[1:]...) },
			func(x [4]int64) bool { return x[0] == x[1]*x[2]*x[3] },
		},
		"AddQuotient": {
			func(m *cpsat.Model, v []cpsat.Var) {
				divisor := m.AddIntFrom(cpsat.Range{Least: least, Most: -1}, cpsat.Range{Least: 1, Most: most})
				m.AddEqual([]cpsat.Term{divisor.Times(1), v[2].Times(-1)}, 0)
				m.AddQuotient(v[0], v[1], divisor)
			},
			func(x [4]int64) bool { return x[2] != 0 && x[0] == x[1]/x[2] },
		},
		"AddRemainder": {
			func(m *cpsat.Model, v []cpsat.Var) {
				divisor := m.AddInt(1, most)
				m.AddEqual([]cpsat.Term{divisor.Times(1), v[2].Times(-1)}, 0)
				m.AddRemainder(v[0], v[1], divisor)
			},
			func(x [4]int64) bool { return x[2] > 0 && x[0] == x[1]%x[2] },
		},
		"AddLookup": {
			func(m *cpsat.Model, v []cpsat.Var) { m.AddLookup(v[0], v[1], v[2], v[3], v[0]) },
			func(x [4]int64) bool { return x[1] >= 0 && x[1] < 3 && x[0] == [3]int64{x[2], x[3], x[0]}[x[1]] },
		},
		"AddOdd": {
			func(m *cpsat.Model, v []cpsat.Var) {
				bools := []cpsat.Var{m.AddBool(), m.AddBool(), m.AddBool(), m.AddBool()}
				for i, b := range bools {
					m.AddEqual([]cpsat.Term{b.Times(1), v[i].Times(-1)}, 0)
				}
				m.AddOdd(bools...)
			},
			func(x [4]int64) bool {
				return min(x[0], x[1], x[2], x[3]) >= 0 && max(x[0], x[1], x[2], x[3]) <= 1 && (x[0]+x[1]+x[2]+x[3])%2 == 1
			},
		},
	} {
		for range 25 {
			m := cpsat.NewModel()
			var vars []cpsat.Var
			var total []cpsat.Term
			for range 4 {
				v := m.AddInt(least, most)
				vars, total = append(vars, v), append(total, v.Times(int64(r.Intn(21)-10)))
			}
			rule.add(m, vars)
			m.Minimize(total)

			lowest := int64(math.MaxInt64)
			for code := range 8 * 8 * 8 * 8 {
				x := [4]int64{int64(code%8) + least, int64(code/8%8) + least, int64(code/64%8) + least, int64(code/512) + least}
				if rule.allows(x) {
					lowest = min(lowest, x[0]*total[0].Times+x[1]*total[1].Times+x[2]*total[2].Times+x[3]*total[3].Times)
				}
			}
			if got := solve(t, m, cpsat.Options{}); got.Status() != cpsat.Optimal || got.Total() != lowest {
				t.Errorf("%s: %v %d, want %d", name, got.Status(), got.Total(), lowest)
			}
		}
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

func TestMistakeHasLine(t *testing.T) {
	low, high := cpsat.Range{Least: -9, Most: -5}, cpsat.Range{Least: 0, Most: 3}
	// Each function is on one line, so that is the line to expect.
	for _, c := range []struct {
		reason string
		build  func(m *cpsat.Model, x cpsat.Var) // x is "boxes", from 0 to 9
	}{
		{`AddExactlyOne was given "boxes" from 0 to 9, but it needs one from 0 to 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddExactlyOne(m.AddBool(), x) }},
		{`AddExactlyOne was given a variable from -1 to 1, but it needs one from 0 to 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddExactlyOne(m.AddInt(-1, 1)) }},
		{`AddAtMostOne was given "boxes" from 0 to 9, but it needs one from 0 to 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddAtMostOne(x) }},
		{`AddOdd was given "boxes" from 0 to 9, but it needs one from 0 to 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddOdd(x) }},
		{`OnlyIf was given "boxes" from 0 to 9, but it needs one from 0 to 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddEqual(nil, 0).OnlyIf(x) }},
		{`Unless was given "boxes" from 0 to 9, but it needs one from 0 to 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddEqual(nil, 0).Unless(x) }},
		{`Task.OnlyIf in AddNoOverlap was given "boxes" from 0 to 9, but it needs one from 0 to 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddNoOverlap(cpsat.Task{Start: x, OnlyIf: []cpsat.Var{x}}) }},
		{`AddInt was given limits in the wrong order, from 5 to 2`, func(m *cpsat.Model, x cpsat.Var) { m.AddInt(5, 2) }},
		{`AddIntFrom was given a range from 5 to 2`, func(m *cpsat.Model, x cpsat.Var) { m.AddIntFrom(cpsat.Range{Least: 5, Most: 2}) }},
		{`AddIntFrom was given no ranges`, func(m *cpsat.Model, x cpsat.Var) { m.AddIntFrom() }},
		{`AddQuotient cannot divide by "boxes" from 0 to 9, because it can be 0`, func(m *cpsat.Model, x cpsat.Var) { m.AddQuotient(x, x, x) }},
		{`AddQuotient cannot divide by a variable from -9 to 3, because it can be 0`, func(m *cpsat.Model, x cpsat.Var) { m.AddQuotient(x, x, m.AddIntFrom(low, high)) }},
		{`AddRemainder cannot divide by "boxes" from 0 to 9, because it can be below 1`, func(m *cpsat.Model, x cpsat.Var) { m.AddRemainder(x, x, x) }},
		{`AddLookup was given an empty list`, func(m *cpsat.Model, x cpsat.Var) { m.AddLookup(x, x) }},
		{`AddCapacity was given an Amount of -1, which is below 0`, func(m *cpsat.Model, x cpsat.Var) { m.AddCapacity(4, cpsat.Use{Task: cpsat.Task{Start: x}, Amount: -1}) }},
		{`AddNoOverlap was given a variable that was never set`, func(m *cpsat.Model, x cpsat.Var) { m.AddNoOverlap(cpsat.Task{Length: 3}) }},
		{`AddNoOverlap was given a task whose length can be below 0`, func(m *cpsat.Model, x cpsat.Var) { m.AddNoOverlap(cpsat.Task{Start: x, Length: -2}) }},
		{`AddNoOverlap was given a task with both a Length and a LengthVar`, func(m *cpsat.Model, x cpsat.Var) { m.AddNoOverlap(cpsat.Task{Start: x, Length: 1, LengthVar: x}) }},
		{`AddCapacity was given numbers that are too large together. Use closer limits or larger units`, func(m *cpsat.Model, x cpsat.Var) { m.AddCapacity(1<<61, cpsat.Use{Task: cpsat.Task{Start: x}}) }},
		{`AddAllowed was given 1 variables, but row 0 has 2 values`, func(m *cpsat.Model, x cpsat.Var) { m.AddAllowed([]cpsat.Var{x}, []int64{1, 2}) }},
		{`AddForbidden was given no variables`, func(m *cpsat.Model, x cpsat.Var) { m.AddForbidden(nil) }},
		{`Maximize was given a Times of math.MinInt64, which cannot be negated`, func(m *cpsat.Model, x cpsat.Var) { m.Maximize([]cpsat.Term{x.Times(math.MinInt64)}) }},
		{`Name was given a name that is not valid UTF-8`, func(m *cpsat.Model, x cpsat.Var) { m.Name(x, "\xff") }},
	} {
		m := cpsat.NewModel()
		x := m.AddInt(0, 9)
		m.Name(x, "boxes")
		c.build(m, x)
		m.AddInt(8, 7) // only the first mistake is reported

		pc := reflect.ValueOf(c.build).Pointer()
		_, line := runtime.FuncForPC(pc).FileLine(pc)
		want := fmt.Sprintf("cpsat: invalid model: %s (model_test.go:%d)", c.reason, line)
		var log strings.Builder
		if _, err := m.Solve(context.Background(), cpsat.Options{Log: &log}); err == nil || err.Error() != want {
			t.Errorf("got  %v\nwant %s", err, want)
		}
		if log.Len() > 0 {
			t.Errorf("%s: CP-SAT was started:\n%s", c.reason, &log)
		}
	}
}

func TestInvalidModel(t *testing.T) {
	for name, c := range map[string]struct {
		reason string
		build  func(m *cpsat.Model)
	}{
		"at most one, not 0 or 1": {"AddAtMostOne was given a variable from 0 to 9", func(m *cpsat.Model) { m.AddAtMostOne(m.AddInt(0, 9), m.AddBool()) }},
		"exactly one, not 0 or 1": {"AddExactlyOne was given a variable from 0 to 9", func(m *cpsat.Model) { m.AddExactlyOne(m.AddInt(0, 9), m.AddBool()) }},
		"only if, not 0 or 1":     {"OnlyIf was given a variable from 0 to 9", func(m *cpsat.Model) { m.AddEqual(nil, 0).OnlyIf(m.AddInt(0, 9)) }},
		"unless, not 0 or 1":      {"Unless was given a variable from 0 to 9", func(m *cpsat.Model) { m.AddEqual(nil, 0).Unless(m.AddInt(0, 9)) }},
		"allowed, short row": {"AddAllowed was given 2 variables, but row 1 has 1 values", func(m *cpsat.Model) {
			m.AddAllowed([]cpsat.Var{m.AddBool(), m.AddBool()}, []int64{0, 1}, []int64{1})
		}},
		"forbidden, long row": {"AddForbidden was given 1 variables, but row 0 has 2 values", func(m *cpsat.Model) {
			m.AddForbidden([]cpsat.Var{m.AddBool()}, []int64{0, 1})
		}},
		"allowed, no variables": {"AddAllowed was given no variables", func(m *cpsat.Model) { m.AddAllowed(nil, nil) }},
		"no ranges":             {"AddIntFrom was given no ranges", func(m *cpsat.Model) { m.SuggestValue(m.AddIntFrom(), 5) }},
		"range reversed":        {"AddIntFrom was given a range from 5 to 2", func(m *cpsat.Model) { m.AddIntFrom(cpsat.Range{Least: 0, Most: 9}, cpsat.Range{Least: 5, Most: 2}) }},
		"ranges at the ends of int64": {"domain", func(m *cpsat.Model) {
			m.AddIntFrom(cpsat.Range{Least: math.MinInt64, Most: math.MaxInt64}, cpsat.Range{Least: math.MinInt64, Most: 0}, cpsat.Range{Least: math.MaxInt64, Most: math.MaxInt64})
		}},
		"divisor can be 0":        {"can be 0", func(m *cpsat.Model) { m.AddQuotient(m.AddBool(), m.AddBool(), m.AddInt(0, 9)) }},
		"remainder, can be 0":     {"can be below 1", func(m *cpsat.Model) { m.AddRemainder(m.AddBool(), m.AddBool(), m.AddInt(0, 9)) }},
		"remainder, can be below": {"can be below 1", func(m *cpsat.Model) { m.AddRemainder(m.AddBool(), m.AddBool(), m.AddInt(-3, -1)) }},
		"lookup in an empty list": {"empty list", func(m *cpsat.Model) { m.AddLookup(m.AddBool(), m.AddBool()) }},
		"odd, not 0 or 1":         {"AddOdd was given a variable from 0 to 9", func(m *cpsat.Model) { m.AddOdd(m.AddInt(0, 9), m.AddBool()) }},
		"rejected without a reason": {"CP-SAT gave no reason", func(m *cpsat.Model) {
			m.AddRemainder(m.AddBool(), m.AddInt(-1<<62+1, 1), m.AddInt(1, 9))
		}},
		"limits reversed": {"wrong order", func(m *cpsat.Model) { m.AddInt(5, 2) }},
		"largest int64":   {"domain", func(m *cpsat.Model) { m.AddInt(0, math.MaxInt64) }},
		"smallest int64":  {"domain", func(m *cpsat.Model) { m.AddInt(math.MinInt64, 0) }},
		"length below 0": {"below 0", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: -2})
		}},
		"amount below 0": {"Amount of -1", func(m *cpsat.Model) {
			m.AddCapacity(4, cpsat.Use{Task: cpsat.Task{Start: m.AddInt(0, 20), Length: 3}, Amount: -1})
		}},
		"optional amount below 0": {"Amount of -1", func(m *cpsat.Model) {
			task := cpsat.Task{Start: m.AddInt(0, 20), Length: 3, OnlyIf: []cpsat.Var{m.AddBool()}}
			m.AddCapacity(4, cpsat.Use{Task: task, Amount: -1})
		}},
		"length of a use below 0": {"AddCapacity ", func(m *cpsat.Model) {
			m.AddCapacity(4, cpsat.Use{Task: cpsat.Task{Start: m.AddInt(0, 20), Length: -2}, Amount: 1})
		}},
		"largest capacity": {"overflow", func(m *cpsat.Model) { m.AddCapacity(math.MaxInt64) }},
		"amounts too large": {"AddCapacity was given numbers that are too large", func(m *cpsat.Model) {
			use := cpsat.Use{Task: cpsat.Task{Start: m.AddInt(0, 20), Length: 3}, Amount: 1 << 60}
			m.AddCapacity(4, use, use)
		}},
		"capacity and time too large": {"AddCapacity was given numbers that are too large", func(m *cpsat.Model) {
			m.AddCapacity(1<<32, cpsat.Use{Task: cpsat.Task{Start: m.AddInt(0, 1<<31), Length: 3}, Amount: 1})
		}},
		"boxes too large": {"AddNoOverlap2D was given numbers that are too large", func(m *cpsat.Model) {
			side := cpsat.Task{Start: m.AddInt(0, 0), LengthVar: m.AddInt(1, 3<<29)}
			m.AddNoOverlap2D(cpsat.Box{X: side, Y: side}, cpsat.Box{X: side, Y: side}, cpsat.Box{X: side, Y: side})
		}},
		"room for boxes too large": {"AddNoOverlap2D was given numbers that are too large", func(m *cpsat.Model) {
			side := cpsat.Task{Start: m.AddInt(0, 1<<32), Length: 1}
			m.AddNoOverlap2D(cpsat.Box{X: side, Y: side})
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
		"task only if, not 0 or 1": {"Task.OnlyIf in AddNoOverlap was given a variable from 0 to 9", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 20), Length: 3, OnlyIf: []cpsat.Var{m.AddInt(0, 9)}})
		}},
		"flexible end could overflow": {"end of a task", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 1<<62-1), LengthVar: m.AddInt(0, 1<<62-1)})
		}},
		"flexible end overflows int64": {"var #0 ", func(m *cpsat.Model) {
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, math.MaxInt64), LengthVar: m.AddInt(0, 5)})
		}},
		"moved box overflows int64": {"var #0 ", func(m *cpsat.Model) {
			x := cpsat.Task{Start: m.AddInt(math.MaxInt64, math.MaxInt64), LengthVar: m.AddInt(0, 5), OnlyIf: []cpsat.Var{m.AddBool()}}
			m.AddNoOverlap2D(cpsat.Box{X: x, Y: cpsat.Task{Start: m.AddInt(0, 9), Length: 1}})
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
	for name, v := range map[string]cpsat.Var{"from another model": foreign, "that was never set": {}} {
		for call, use := range map[string]func(m *cpsat.Model){
			"AddEqual":        func(m *cpsat.Model) { m.AddEqual([]cpsat.Term{v.Times(1)}, 1) },
			"AddAtLeast":      func(m *cpsat.Model) { m.AddAtLeast([]cpsat.Term{v.Times(1)}, 1) },
			"AddAtMost":       func(m *cpsat.Model) { m.AddAtMost([]cpsat.Term{v.Times(1)}, 1) },
			"AddAtMostOne":    func(m *cpsat.Model) { m.AddAtMostOne(v) },
			"AddExactlyOne":   func(m *cpsat.Model) { m.AddExactlyOne(m.AddBool(), v) },
			"OnlyIf":          func(m *cpsat.Model) { m.AddEqual(nil, 0).OnlyIf(m.AddBool(), v) },
			"Unless":          func(m *cpsat.Model) { m.AddEqual(nil, 0).Unless(m.AddBool(), v) },
			"AddAllDifferent": func(m *cpsat.Model) { m.AddAllDifferent(m.AddBool(), v) },
			"AddAllowed":      func(m *cpsat.Model) { m.AddAllowed([]cpsat.Var{v}, []int64{1}) },
			"AddForbidden":    func(m *cpsat.Model) { m.AddForbidden([]cpsat.Var{v}, []int64{1}) },
			"AddLargest":      func(m *cpsat.Model) { m.AddLargest(m.AddBool(), v) },
			"AddSmallest":     func(m *cpsat.Model) { m.AddSmallest(v, m.AddBool()) },
			"AddProduct":      func(m *cpsat.Model) { m.AddProduct(m.AddBool(), v) },
			"AddQuotient":     func(m *cpsat.Model) { m.AddQuotient(m.AddBool(), v, m.AddInt(1, 1)) },
			"AddRemainder":    func(m *cpsat.Model) { m.AddRemainder(m.AddBool(), m.AddBool(), v) },
			"AddLookup":       func(m *cpsat.Model) { m.AddLookup(m.AddBool(), v, m.AddBool()) },
			"AddOdd":          func(m *cpsat.Model) { m.AddOdd(m.AddBool(), v) },
			"Minimize":        func(m *cpsat.Model) { m.Minimize([]cpsat.Term{v.Times(1)}) },
			"Maximize":        func(m *cpsat.Model) { m.Maximize([]cpsat.Term{v.Times(1)}) },
			"SuggestValue":    func(m *cpsat.Model) { m.SuggestValue(v, 1) },
			"AddNoOverlap":    func(m *cpsat.Model) { m.AddNoOverlap(cpsat.Task{Start: v, Length: 1}) },
			"Name":            func(m *cpsat.Model) { m.Name(v, "boxes") },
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
				wantInvalid(t, m, call+" was given a variable "+name+" (model_test.go:")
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
	v := m.AddInt(0, math.MaxInt64)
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

// addRandomRule adds one rule to m, about variables from vars and numbers from pick.
func addRandomRule(r *rand.Rand, m *cpsat.Model, vars []cpsat.Var, pick func() int64) {
	v := func() cpsat.Var { return vars[r.Intn(len(vars))] }
	switch r.Intn(10) {
	case 0:
		m.AddAllDifferent(v(), v(), v())
	case 1:
		m.AddAllowed([]cpsat.Var{v(), v()}, []int64{pick(), pick()}, []int64{pick(), pick()})
	case 2:
		m.AddForbidden([]cpsat.Var{v(), v()}, []int64{pick(), pick()}, []int64{pick(), pick()})
	case 3:
		m.AddLargest(v(), v(), v())
	case 4:
		m.AddSmallest(v(), v(), v())
	case 5:
		m.AddProduct(v(), v(), v())
	case 6:
		m.AddQuotient(v(), v(), v())
	case 7:
		m.AddRemainder(v(), v(), v())
	case 8:
		m.AddLookup(v(), v(), v(), v())
	case 9:
		m.AddOdd(v(), v(), v())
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
			switch r.Intn(9) {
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
			default:
				addRandomRule(r, m, vars, pick)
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
		result, err := m.Solve(context.Background(), cpsat.Options{StepLimit: 0.05, TimeLimit: time.Second})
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
	for name, v := range map[string]cpsat.Var{"from another model": cpsat.NewModel().AddBool(), "that was never set": {}} {
		t.Run(name, func(t *testing.T) {
			m := cpsat.NewModel()
			m.AddNoOverlap(cpsat.Task{Start: m.AddInt(0, 9), Length: 1, OnlyIf: []cpsat.Var{m.AddBool(), v}})
			wantInvalid(t, m, "Task.OnlyIf in AddNoOverlap was given a variable "+name)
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

// Limits with a gap must not cut the end of the task short.
func TestFlexibleLengthWithGap(t *testing.T) {
	m := cpsat.NewModel()
	start := m.AddIntFrom(cpsat.Range{Least: 0, Most: 1}, cpsat.Range{Least: 8, Most: 9})
	length := m.AddIntFrom(cpsat.Range{Least: 1, Most: 2}, cpsat.Range{Least: 5, Most: 6})
	m.AddNoOverlap(cpsat.Task{Start: start, LengthVar: length}, cpsat.Task{Start: m.AddInt(4, 4), Length: 2})
	m.Maximize([]cpsat.Term{start.Times(1), length.Times(1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 15 {
		t.Fatal(r.Status(), r.Total())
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

// Both crates would be in the same place, so the answer is to load neither. If
// CP-SAT 9.15 gets the boxes as they are, it says that there is no answer.
func TestBoxLengthFromCondition(t *testing.T) {
	for _, wide := range []int64{1, 3} {
		m := cpsat.NewModel()
		load := m.AddBool()
		x, y, width := m.AddInt(0, 1), m.AddInt(0, 0), load
		if wide > 1 {
			width = m.AddInt(0, wide)
			m.AddEqual([]cpsat.Term{width.Times(1), load.Times(-wide)}, 0)
		}
		crate := cpsat.Box{
			X: cpsat.Task{Start: x, LengthVar: width, OnlyIf: []cpsat.Var{load}},
			Y: cpsat.Task{Start: y, Length: 2},
		}
		m.AddNoOverlap2D(crate, crate)
		wantValues(t, m, 0, map[cpsat.Var]int64{load: 0})
	}
}

// Starts, lengths and conditions come from the same few variables. CP-SAT 9.15
// gets about 1 of 15 such models wrong if it gets the boxes as they are. Compare
// each lowest total with a search through every answer.
func TestBoxesWithSharedVariables(t *testing.T) {
	limits := [4][2]int64{{0, 1}, {0, 1}, {0, 2}, {-1, 1}}
	type side struct {
		start, length, condition int   // places in limits, or -1 for none
		fixed                    int64 // the length if there is no variable for it
	}
	for seed := range int64(4) {
		t.Run(fmt.Sprint("seed ", seed), func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewSource(seed))
			for i := range 800 {
				m := cpsat.NewModel()
				var vars []cpsat.Var
				var total []cpsat.Term
				for _, limit := range limits {
					v := m.AddInt(limit[0], limit[1])
					vars, total = append(vars, v), append(total, v.Times(int64(r.Intn(21)-10)))
				}
				randomSide := func() (side, cpsat.Task) {
					s := side{start: r.Intn(4), length: r.Intn(3), condition: r.Intn(3) - 1}
					task := cpsat.Task{Start: vars[s.start]}
					if r.Intn(2) == 0 {
						s.length, s.fixed = -1, int64(r.Intn(4))
						task.Length = s.fixed
					} else {
						task.LengthVar = vars[s.length]
					}
					if s.condition >= 0 {
						task.OnlyIf = []cpsat.Var{vars[s.condition]}
					}
					return s, task
				}
				var sides [][2]side
				var boxes []cpsat.Box
				for range r.Intn(3) + 2 {
					x, taskX := randomSide()
					y, taskY := randomSide()
					sides, boxes = append(sides, [2]side{x, y}), append(boxes, cpsat.Box{X: taskX, Y: taskY})
				}
				m.AddNoOverlap2D(boxes...)
				m.Minimize(total)

				var x [4]int64
				counts := func(box [2]side) bool {
					return (box[0].condition < 0 || x[box[0].condition] == 1) && (box[1].condition < 0 || x[box[1].condition] == 1)
				}
				end := func(s side) int64 {
					if s.length < 0 {
						return x[s.start] + s.fixed
					}
					return x[s.start] + x[s.length]
				}
				overlap := func(a, b side) bool { return end(a) > x[b.start] && end(b) > x[a.start] }
				want, lowest := cpsat.Infeasible, int64(0)
				for code := range 2 * 2 * 3 * 3 {
					x = [4]int64{int64(code % 2), int64(code / 2 % 2), int64(code / 4 % 3), int64(code/12) - 1}
					fits, sum := true, int64(0)
					for j, a := range sides {
						for _, b := range sides[:j] {
							if counts(a) && counts(b) && overlap(a[0], b[0]) && overlap(a[1], b[1]) {
								fits = false
							}
						}
					}
					for j, term := range total {
						sum += x[j] * term.Times
					}
					if fits && (want == cpsat.Infeasible || sum < lowest) {
						want, lowest = cpsat.Optimal, sum
					}
				}
				if got := solve(t, m, cpsat.Options{}); got.Status() != want || got.Total() != lowest {
					t.Errorf("model %d: %v %d, want %v %d", i, got.Status(), got.Total(), want, lowest)
				}
			}
		})
	}
}

// Both optional tasks can be ignored. CP-SAT 9.15 says that this has no answer
// if it is given these tasks of length 1 as they are.
func TestCapacityOptionalTasksOfLengthOne(t *testing.T) {
	m := cpsat.NewModel()
	start, choice := m.AddInt(-1, 0), m.AddBool()
	task := func(onlyIf ...cpsat.Var) cpsat.Task {
		return cpsat.Task{Start: start, LengthVar: m.AddInt(1, 1), OnlyIf: onlyIf}
	}
	m.AddCapacity(1,
		cpsat.Use{Task: task(choice), Amount: 1},
		cpsat.Use{Task: task(choice), Amount: 4},
		cpsat.Use{Task: task(), Amount: 1},
	)
	m.Maximize([]cpsat.Term{choice.Times(1)})
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal || r.Total() != 0 {
		t.Fatal(r.Status(), r.Total())
	}
}

// Three tasks with times so large that CP-SAT 9.15 ends the program or finds no
// answer, unless its cuts are off.
func TestLargeTimes(t *testing.T) {
	flexible := func(m *cpsat.Model) []cpsat.Task {
		return []cpsat.Task{
			{Start: m.AddInt(0, 1_000_000_000), Length: 1},
			{Start: m.AddInt(0, 0), Length: 800_000_000},
			{Start: m.AddInt(0, 109_000_000), LengthVar: m.AddInt(200_000_000, 623_000_000)},
		}
	}
	timestamps := func(m *cpsat.Model) []cpsat.Task { // nanoseconds since 1970
		const now = 1_800_000_000_000_000_000
		return []cpsat.Task{
			{Start: m.AddInt(now, now+1), Length: 50},
			{Start: m.AddInt(now, now+100), Length: 3},
			{Start: m.AddInt(now, now+109), Length: 400},
		}
	}
	capacity := func(most int64, amounts ...int64) func(*cpsat.Model, []cpsat.Task) {
		return func(m *cpsat.Model, tasks []cpsat.Task) {
			var uses []cpsat.Use
			for i, task := range tasks {
				uses = append(uses, cpsat.Use{Task: task, Amount: amounts[i]})
			}
			m.AddCapacity(most, uses...)
		}
	}
	for name, c := range map[string]struct {
		tasks func(*cpsat.Model) []cpsat.Task
		rule  func(*cpsat.Model, []cpsat.Task)
	}{
		"capacity":                   {flexible, capacity(91, 1, 1, 90)},
		"capacity with timestamps":   {timestamps, capacity(1, 1, 1, 1)},
		"no overlap with timestamps": {timestamps, func(m *cpsat.Model, tasks []cpsat.Task) { m.AddNoOverlap(tasks...) }},
		"boxes with timestamps": {timestamps, func(m *cpsat.Model, tasks []cpsat.Task) {
			var boxes []cpsat.Box
			for _, task := range tasks {
				boxes = append(boxes, cpsat.Box{X: task, Y: cpsat.Task{Start: m.AddInt(0, 0), Length: 1}})
			}
			m.AddNoOverlap2D(boxes...)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			m := cpsat.NewModel()
			c.rule(m, c.tasks(m))
			for _, options := range []cpsat.Options{{}, {LinearizationLevel: 2}, {Workers: 8}} {
				if r := solve(t, m, options); r.Status() != cpsat.Optimal {
					t.Errorf("%+v: %v", options, r.Status())
				}
				if answers, _, err := m.SolveMany(t.Context(), options, 2); err != nil || len(answers) != 2 {
					t.Errorf("SolveMany with %+v: %d answers, %v", options, len(answers), err)
				}
			}
		})
	}
}

// Without cuts some schedules are far slower, so ordinary ones keep them.
func TestCutsAreOffOnlyForLargeTimes(t *testing.T) {
	for _, c := range []struct {
		latest  int64
		options cpsat.Options
		off     bool
	}{
		{1_000_000, cpsat.Options{LinearizationLevel: 2}, false},
		{1_000_000, cpsat.Options{Workers: 8}, false},
		{1 << 40, cpsat.Options{}, false}, // one worker at level 1 makes no cuts for tasks
		{1 << 40, cpsat.Options{LinearizationLevel: 2}, true},
		{1 << 40, cpsat.Options{Workers: 8}, true},
	} {
		m := cpsat.NewModel()
		m.AddNoOverlap(
			cpsat.Task{Start: m.AddInt(0, c.latest), Length: 3},
			cpsat.Task{Start: m.AddInt(0, c.latest), Length: 2},
		)
		var log bytes.Buffer
		c.options.Log = &log
		solve(t, m, c.options)
		if off := strings.Contains(log.String(), "cut_level: 0"); off != c.off {
			t.Errorf("times up to %d with %+v: cuts off is %t", c.latest, c.options, off)
		}
	}
}
