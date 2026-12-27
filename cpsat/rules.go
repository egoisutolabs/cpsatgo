package cpsat

import (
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

// expressions returns times × each variable.
func expressions(indexes []int32, times int64) []*cpmodel.LinearExpressionProto {
	all := make([]*cpmodel.LinearExpressionProto, len(indexes))
	for i, index := range indexes {
		all[i] = &cpmodel.LinearExpressionProto{Vars: []int32{index}, Coeffs: []int64{times}}
	}
	return all
}
