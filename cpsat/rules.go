package cpsat

import (
	"fmt"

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

// expressions returns times × each variable.
func expressions(indexes []int32, times int64) []*cpmodel.LinearExpressionProto {
	all := make([]*cpmodel.LinearExpressionProto, len(indexes))
	for i, index := range indexes {
		all[i] = &cpmodel.LinearExpressionProto{Vars: []int32{index}, Coeffs: []int64{times}}
	}
	return all
}
