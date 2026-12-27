package cpsat

import (
	"fmt"
	"io"
	"math"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/egoisutolabs/cpsatgo/internal/satparameters"
)

// Options controls a solve. A field left at zero has its default, so Options{}
// is the same as [DefaultOptions].
type Options struct {
	// TimeLimit stops the solve after this long and keeps the best answer so
	// far. The default is no limit. Unlike a context deadline, it is not an error.
	TimeLimit time.Duration

	// StepLimit stops the solve after this much work, in CP-SAT's own unit of
	// very roughly one second. Unlike TimeLimit, a busy computer cannot change
	// the answer. The default is no limit.
	StepLimit float64

	// GapLimit stops the solve once the total is proven to be this close to the
	// best, as a share of the total: 0.05 is within 5%. The status is then
	// [Feasible], or [Optimal] if the total is also the best. The default is no
	// limit.
	GapLimit float64

	// Workers is how many threads search at once. The default is 1, which is
	// repeatable. CP-SAT's own default is every core.
	Workers int

	// Seed changes the order of the search. The default is 1.
	Seed int32

	// LinearizationLevel is how much CP-SAT uses linear programming. The
	// default is 1. Level 2 can be far faster when many constraints are about
	// variables that are 0 or 1. Use -1 for none, which CP-SAT calls level 0.
	LinearizationLevel int32

	// Log is where to write CP-SAT's own log of the solve, which helps to see why
	// it is slow. The log comes in one piece when the solve ends, however it ends.
	// It does not change the answer, and neither does an error from Log. The
	// default is to write nothing.
	Log io.Writer
}

// DefaultOptions returns the defaults written out in full.
func DefaultOptions() Options { return Options{Workers: 1, Seed: 1, LinearizationLevel: 1} }

const maxWorkers = 10_000 // CP-SAT's own limit

// parameters checks the options here because CP-SAT reports a bad one as an
// invalid model.
func (o Options) parameters() (*satparameters.SatParameters, error) {
	switch {
	case o.TimeLimit < 0:
		return nil, &InvalidOptionsError{fmt.Sprintf("TimeLimit is %v", o.TimeLimit)}
	case !(o.StepLimit >= 0): // also true for NaN
		return nil, &InvalidOptionsError{fmt.Sprintf("StepLimit is %v", o.StepLimit)}
	case !(o.GapLimit >= 0) || math.IsInf(o.GapLimit, 1):
		return nil, &InvalidOptionsError{fmt.Sprintf("GapLimit is %v", o.GapLimit)}
	case o.Workers < 0 || o.Workers > maxWorkers:
		return nil, &InvalidOptionsError{fmt.Sprintf("Workers is %d, not from 0 to %d", o.Workers, maxWorkers)}
	case o.LinearizationLevel < -1 || o.LinearizationLevel > 2:
		return nil, &InvalidOptionsError{fmt.Sprintf("LinearizationLevel is %d, not from -1 to 2", o.LinearizationLevel)}
	}
	defaults := DefaultOptions()
	if o.Workers == 0 {
		o.Workers = defaults.Workers
	}
	if o.Seed == 0 {
		o.Seed = defaults.Seed
	}
	switch o.LinearizationLevel {
	case 0:
		o.LinearizationLevel = defaults.LinearizationLevel
	case -1:
		o.LinearizationLevel = 0
	}
	p := &satparameters.SatParameters{
		NumWorkers:         proto.Int32(int32(o.Workers)),
		RandomSeed:         proto.Int32(o.Seed),
		LinearizationLevel: proto.Int32(o.LinearizationLevel),
		// Never let CP-SAT handle Ctrl-C. It keeps its handler per thread, so a
		// signal on any other thread ends the whole program.
		CatchSigintSignal: proto.Bool(false),
	}
	if o.TimeLimit > 0 {
		p.MaxTimeInSeconds = proto.Float64(o.TimeLimit.Seconds())
	}
	if o.StepLimit > 0 {
		p.MaxDeterministicTime = proto.Float64(o.StepLimit)
	}
	if o.GapLimit > 0 {
		p.RelativeGapLimit = proto.Float64(o.GapLimit)
	}
	if o.Log != nil {
		p.LogSearchProgress = proto.Bool(true)
		p.LogToResponse = proto.Bool(true)
		p.LogToStdout = proto.Bool(false) // on by default
	}
	return p, nil
}
