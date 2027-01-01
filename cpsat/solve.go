package cpsat

/*
#include <stdlib.h>
#include "ortools/sat/c_api/cp_solver_c.h"
*/
import "C"

import (
	"context"
	"fmt"
	"io"
	"math"
	"unsafe"

	"google.golang.org/protobuf/proto"

	"github.com/egoisutolabs/cpsatgo/internal/cpmodel"
	"github.com/egoisutolabs/cpsatgo/internal/satparameters"
)

// Solve looks for the answer with the lowest total, or with the highest after
// [Model.Maximize].
//
// Finding no answer is a [Status] and not an error. The errors are
// *[InvalidModelError], *[InvalidOptionsError], and ctx.Err() if ctx ends
// first. With ctx.Err() the result is not nil: it has the best answer so far,
// or the status [Unknown] if there is none.
func (m *Model) Solve(ctx context.Context, options Options) (*Result, error) {
	if err := ctx.Err(); err != nil {
		return &Result{model: m}, err
	}
	if m.firstBad != nil {
		return nil, m.firstBad
	}
	parameters, err := options.parameters()
	if err != nil {
		return nil, err
	}
	// Only level 2 makes cuts for tasks, but one of several workers can use it too.
	if m.largeTimes && (parameters.GetLinearizationLevel() > 1 || parameters.GetNumWorkers() > 1) {
		parameters.CutLevel = proto.Int32(0)
	}
	response, err := solve(ctx, &m.proto, parameters)
	if err != nil {
		return nil, err
	}
	if options.Log != nil { // before the status, so that an invalid model has a log too
		io.WriteString(options.Log, response.SolveLog)
	}

	result := &Result{model: m, steps: response.DeterministicTime}
	switch response.Status {
	case cpmodel.CpSolverStatus_UNKNOWN:
		return result, ctx.Err()
	case cpmodel.CpSolverStatus_INFEASIBLE:
		result.status = Infeasible
		return result, nil
	case cpmodel.CpSolverStatus_MODEL_INVALID:
		reason := response.SolutionInfo
		if reason == "" { // seen with limits near CP-SAT's largest numbers
			reason = "CP-SAT gave no reason, but the limits of a variable may be too wide"
		}
		return nil, &InvalidModelError{Reason: reason}
	case cpmodel.CpSolverStatus_OPTIMAL:
		result.status = Optimal
	case cpmodel.CpSolverStatus_FEASIBLE:
		result.status = Feasible
	default:
		return nil, fmt.Errorf("cpsat: unexpected status %v", response.Status)
	}
	if len(response.Solution) != len(m.proto.Variables) {
		return nil, fmt.Errorf("cpsat: got %d values for %d variables", len(response.Solution), len(m.proto.Variables))
	}
	result.values = response.Solution
	if result.values == nil { // an empty model has an answer with no values
		result.values = []int64{}
	}
	// objective_value is a decimal and can be slightly off, so add up the total
	// here. CP-SAT has already rejected any model whose total could overflow.
	for i, v := range m.proto.GetObjective().GetVars() {
		result.total += m.proto.Objective.Coeffs[i] * result.values[v]
	}
	result.bound = response.InnerObjectiveLowerBound
	if m.proto.GetObjective().GetScalingFactor() < 0 { // set by Maximize
		result.total, result.bound = -result.total, -result.bound
	}
	if result.status == Feasible {
		return result, ctx.Err()
	}
	if result.total != result.bound { // CP-SAT calls it optimal at GapLimit too
		result.status = Feasible
	}
	return result, nil // finished, even if ctx has ended since
}

// solve runs CP-SAT and stops it early when ctx ends.
func solve(ctx context.Context, model *cpmodel.CpModelProto, parameters *satparameters.SatParameters) (*cpmodel.CpSolverResponse, error) {
	modelBytes, err := proto.Marshal(model)
	if err != nil {
		return nil, fmt.Errorf("cpsat: encode model: %w", err)
	}
	if len(modelBytes) > math.MaxInt32 { // CP-SAT would end the program
		return nil, &InvalidModelError{Reason: "the model is larger than 2 GB"}
	}
	parameterBytes, err := proto.Marshal(parameters)
	if err != nil {
		return nil, fmt.Errorf("cpsat: encode parameters: %w", err)
	}
	cModel, cParameters := C.CBytes(modelBytes), C.CBytes(parameterBytes)
	defer C.free(cModel)
	defer C.free(cParameters)

	env := C.SolveCpNewEnv()
	defer C.SolveCpDestroyEnv(env)
	finished, watcherDone := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(watcherDone)
		select {
		case <-ctx.Done():
			C.SolveCpStopSearch(env)
		case <-finished:
		}
	}()

	var reply unsafe.Pointer
	var size C.int
	C.SolveCpInterruptible(env, cModel, C.int(len(modelBytes)), cParameters, C.int(len(parameterBytes)), &reply, &size)
	defer C.free(reply)
	close(finished)
	<-watcherDone // or it could stop an env that is already destroyed

	response := &cpmodel.CpSolverResponse{}
	if err := proto.Unmarshal(C.GoBytes(reply, size), response); err != nil {
		return nil, fmt.Errorf("cpsat: decode reply: %w", err)
	}
	return response, nil
}
