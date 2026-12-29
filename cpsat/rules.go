package cpsat

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/egoisutolabs/cpsatgo/internal/cpmodel"
)

// AddAllDifferent requires every variable to have a value of its own. One
// variable given twice can never differ from itself, so then the model has no
// answer.
func (m *Model) AddAllDifferent(vars ...Var) {
	if indexes, ok := m.indexes("AddAllDifferent", vars); ok {
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_AllDiff{AllDiff: &cpmodel.AllDifferentConstraintProto{
				Exprs: expressions(indexes, 1),
			}},
		})
	}
}

// AddAllowed requires the values of vars, taken together, to be one of the rows.
// Each row has one value for each variable, in the same order. With no rows, the
// model has no answer.
func (m *Model) AddAllowed(vars []Var, rows ...[]int64) { m.addTable("AddAllowed", vars, rows, false) }

// AddForbidden requires the values of vars, taken together, to be none of the
// rows. Each row has one value for each variable, in the same order.
func (m *Model) AddForbidden(vars []Var, rows ...[]int64) {
	m.addTable("AddForbidden", vars, rows, true)
}

func (m *Model) addTable(call string, vars []Var, rows [][]int64, forbidden bool) {
	indexes, ok := m.indexes(call, vars)
	if !ok {
		return
	}
	if len(vars) == 0 {
		m.reject(call + " was given no variables")
		return
	}
	// CP-SAT gets one flat list, so a short row would shift all later ones.
	values := make([]int64, 0, len(rows)*len(vars))
	for i, row := range rows {
		if len(row) != len(vars) {
			m.reject(fmt.Sprintf("%s was given %d variables, but row %d has %d values", call, len(vars), i, len(row)))
			return
		}
		values = append(values, row...)
	}
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_Table{Table: &cpmodel.TableConstraintProto{
			Exprs: expressions(indexes, 1), Values: values, Negated: forbidden,
		}},
	})
}

// Range is every whole number from Least to Most, both included.
type Range struct{ Least, Most int64 }

// AddIntFrom adds a variable whose value is in at least one of the ranges. They
// may be in any order, and they may overlap.
func (m *Model) AddIntFrom(ranges ...Range) Var {
	if len(ranges) == 0 {
		m.reject("AddIntFrom was given no ranges")
		return m.AddInt(0, 0)
	}
	// CP-SAT wants them sorted, and apart by more than 1.
	ranges = slices.Clone(ranges)
	slices.SortFunc(ranges, func(a, b Range) int { return cmp.Compare(a.Least, b.Least) })
	var domain []int64
	for _, r := range ranges {
		if r.Least > r.Most {
			m.reject(fmt.Sprintf("AddIntFrom was given a range from %d to %d", r.Least, r.Most))
			return m.AddInt(0, 0)
		}
		last := len(domain) - 1
		if last < 0 || (r.Least > domain[last] && r.Least-1 > domain[last]) { // in this order, r.Least-1 cannot overflow
			domain = append(domain, r.Least, r.Most)
		} else {
			domain[last] = max(domain[last], r.Most)
		}
	}
	return m.addVar(domain...)
}

// AddLargest makes target equal to the largest of vars. With no vars, the model
// has no answer.
func (m *Model) AddLargest(target Var, vars ...Var) { m.addLargest("AddLargest", 1, target, vars) }

// AddSmallest makes target equal to the smallest of vars. With no vars, the
// model has no answer.
func (m *Model) AddSmallest(target Var, vars ...Var) { m.addLargest("AddSmallest", -1, target, vars) }

// addLargest works on times × each variable. CP-SAT only has a largest rule, and
// the smallest is the largest of the negated variables, negated.
func (m *Model) addLargest(call string, times int64, target Var, vars []Var) {
	if argument, ok := m.argument(call, times, target, vars...); ok {
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_LinMax{LinMax: argument},
		})
	}
}

// AddProduct makes target equal to all the factors multiplied together. A
// product outside the limits of target is not allowed. The product of no factors
// is 1.
func (m *Model) AddProduct(target Var, factors ...Var) {
	if argument, ok := m.argument("AddProduct", 1, target, factors...); ok {
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_IntProd{IntProd: argument},
		})
	}
}

// AddQuotient makes target equal to number / divisor, rounded toward zero as in
// Go. The limits of divisor must leave out 0.
func (m *Model) AddQuotient(target, number, divisor Var) {
	if argument, ok := m.argument("AddQuotient", 1, target, number, divisor); ok {
		domain := m.proto.Variables[divisor.index].Domain
		for i := 0; i < len(domain); i += 2 {
			if domain[i] <= 0 && domain[i+1] >= 0 {
				m.reject("AddQuotient cannot divide by " + m.describe(divisor) + ", because it can be 0")
				return
			}
		}
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_IntDiv{IntDiv: argument},
		})
	}
}

// AddRemainder makes target equal to number % divisor, which has the sign of
// number as in Go. The least that divisor can be must be 1 or more. A solve
// can outlast its limits if number is very wide; see the modeling guide.
func (m *Model) AddRemainder(target, number, divisor Var) {
	if argument, ok := m.argument("AddRemainder", 1, target, number, divisor); ok {
		if least, _ := m.limits(divisor); least < 1 {
			m.reject("AddRemainder cannot divide by " + m.describe(divisor) + ", because it can be below 1")
			return
		}
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_IntMod{IntMod: argument},
		})
	}
}

// AddLookup makes target equal to the variable at position in list. Positions
// start at 0, and one outside the list is not allowed. An empty list is a mistake.
func (m *Model) AddLookup(target, position Var, list ...Var) {
	indexes, ok := m.indexes("AddLookup", append([]Var{target, position}, list...))
	if !ok {
		return
	}
	if len(list) == 0 {
		m.reject("AddLookup was given an empty list")
		return
	}
	all := expressions(indexes, 1)
	m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
		Constraint: &cpmodel.ConstraintProto_Element{Element: &cpmodel.ElementConstraintProto{
			LinearTarget: all[0], LinearIndex: all[1], Exprs: all[2:],
		}},
	})
}

// AddOdd requires an odd number of the variables to be 1. Each must be limited
// to 0 and 1, as those from [Model.AddBool] are. With no variables, the model has
// no answer. For an even number, add a variable that is always 1.
func (m *Model) AddOdd(bools ...Var) {
	if literals, ok := m.choices("AddOdd", bools); ok {
		m.proto.Constraints = append(m.proto.Constraints, &cpmodel.ConstraintProto{
			Constraint: &cpmodel.ConstraintProto_BoolXor{BoolXor: &cpmodel.BoolArgumentProto{Literals: literals}},
		})
	}
}

// argument returns times × target and times × each of vars, the form that most
// of CP-SAT's arithmetic takes, or ok == false if a variable is not from m.
func (m *Model) argument(call string, times int64, target Var, vars ...Var) (argument *cpmodel.LinearArgumentProto, ok bool) {
	indexes, ok := m.indexes(call, append([]Var{target}, vars...))
	if !ok {
		return nil, false
	}
	all := expressions(indexes, times)
	return &cpmodel.LinearArgumentProto{Target: all[0], Exprs: all[1:]}, true
}

// expressions returns times × each variable.
func expressions(indexes []int32, times int64) []*cpmodel.LinearExpressionProto {
	all := make([]*cpmodel.LinearExpressionProto, len(indexes))
	for i, index := range indexes {
		all[i] = &cpmodel.LinearExpressionProto{Vars: []int32{index}, Coeffs: []int64{times}}
	}
	return all
}
