package cpsat

import "testing"

// A result does not show the starting answer, so look at the model itself.
func TestSuggestValueInRanges(t *testing.T) {
	for value, want := range map[int64]int64{30: 30, 20: 20, 0: 0, 99: 40, -5: 0} {
		m := NewModel()
		x := m.AddIntFrom(Range{20, 40}, Range{0, 0})
		m.SuggestValue(x, value)
		if got := m.proto.SolutionHint.Values[0]; got != want {
			t.Errorf("suggested %d, got %d, want %d", value, got, want)
		}
	}
}
