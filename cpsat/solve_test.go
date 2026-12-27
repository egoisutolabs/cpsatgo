package cpsat_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/egoisutolabs/cpsatgo/cpsat"
)

// hardModel takes far longer than any test to prove optimal. All its answers
// have a negative total.
func hardModel() (*cpsat.Model, []cpsat.Var) {
	r := rand.New(rand.NewSource(7))
	m := cpsat.NewModel()
	vars := make([]cpsat.Var, 150)
	cost := make([]cpsat.Term, len(vars))
	for i := range vars {
		vars[i] = m.AddBool()
		cost[i] = vars[i].Times(-int64(r.Intn(500) + 300))
	}
	for range 15 {
		sum, all := make([]cpsat.Term, len(vars)), int64(0)
		for i, v := range vars {
			sum[i] = v.Times(int64(r.Intn(1000) + 1))
			all += sum[i].Times
		}
		m.AddAtMost(sum, all/2)
	}
	m.Minimize(cost)
	return m, vars
}

// coverModel picks sets so that each item is in exactly one of them. The lowest
// total is worked out separately, without CP-SAT.
func coverModel(r *rand.Rand, items, sets int) (m *cpsat.Model, lowest int64) {
	m = cpsat.NewModel()
	members, cost := make([]int, sets), make([]int64, sets)
	uses, total := make([][]cpsat.Term, items), make([]cpsat.Term, sets)
	for s := range sets {
		for members[s] == 0 {
			for i := range items {
				if r.Intn(4) == 0 {
					members[s] |= 1 << i
				}
			}
		}
		cost[s] = int64(r.Intn(100_000) - 50_000)
		v := m.AddBool()
		total[s] = v.Times(cost[s])
		for i := range items {
			if members[s]>>i&1 == 1 {
				uses[i] = append(uses[i], v.Times(1))
			}
		}
	}
	for _, sum := range uses {
		m.AddEqual(sum, 1)
	}
	m.Minimize(total)

	best := make([]int64, 1<<items) // best[x] is the lowest cost to cover exactly x
	for x := range best {
		best[x] = math.MaxInt64
	}
	best[0] = 0
	for x, sofar := range best {
		if sofar == math.MaxInt64 {
			continue
		}
		for s, set := range members {
			if x&set == 0 {
				best[x|set] = min(best[x|set], sofar+cost[s])
			}
		}
	}
	return m, best[len(best)-1]
}

func TestInvalidOptions(t *testing.T) {
	m := cpsat.NewModel()
	for _, o := range []cpsat.Options{
		{TimeLimit: -1}, {StepLimit: -1}, {StepLimit: math.NaN()}, {Workers: -1}, {Workers: 10_001},
		{GapLimit: -0.05}, {GapLimit: math.Inf(1)}, {GapLimit: math.Inf(-1)}, {GapLimit: math.NaN()},
		{LinearizationLevel: -2}, {LinearizationLevel: 3},
	} {
		_, err := m.Solve(context.Background(), o)
		var invalid *cpsat.InvalidOptionsError
		if !errors.As(err, &invalid) {
			t.Errorf("%+v: got %v, want an InvalidOptionsError", o, err)
		}
	}
	for _, o := range []cpsat.Options{
		{}, {StepLimit: math.Inf(1)}, {TimeLimit: math.MaxInt64}, {Workers: 2}, {Seed: -5}, {LinearizationLevel: -1}, {LinearizationLevel: 2},
	} {
		if r := solve(t, m, o); r.Status() != cpsat.Optimal {
			t.Errorf("%+v: %v", o, r.Status())
		}
	}
}

func answer(r *cpsat.Result, vars []cpsat.Var) string {
	var s strings.Builder
	bound, ok := r.Bound()
	fmt.Fprint(&s, r.Status(), r.Total(), bound, ok)
	for _, v := range vars {
		value, _ := r.Value(v)
		fmt.Fprint(&s, " ", value)
	}
	return s.String()
}

func TestStepLimit(t *testing.T) {
	t.Parallel()
	seen := map[cpsat.Status]bool{}
	for _, limit := range []float64{1e-9, 0.01, 0.1, 0.5} {
		var first string
		for try := range 3 {
			m, vars := hardModel()
			o := cpsat.DefaultOptions()
			if try == 2 {
				o = cpsat.Options{} // must mean the same
			}
			o.StepLimit = limit
			r := solve(t, m, o)
			seen[r.Status()] = true
			got := answer(r, vars)
			if try == 0 {
				first = got
			} else if got != first {
				t.Errorf("limit %g gave two results:\n%s\n%s", limit, first, got)
			}
			// 0 would be a wrong bound here: every answer has a negative total.
			if bound, ok := r.Bound(); ok != (r.Status() == cpsat.Feasible) || (ok && bound > r.Total()) {
				t.Errorf("limit %g: %v, total %d, bound %d %v", limit, r.Status(), r.Total(), bound, ok)
			}
		}
	}
	if !seen[cpsat.Unknown] || !seen[cpsat.Feasible] || len(seen) != 2 {
		t.Errorf("statuses %v, want Unknown and Feasible", seen)
	}
}

func TestSteps(t *testing.T) {
	t.Parallel()
	steps := func(limit float64) float64 {
		m, _ := hardModel()
		return solve(t, m, cpsat.Options{StepLimit: limit}).Steps()
	}
	short := steps(0.1)
	if short < 0.1 || short >= 0.12 {
		t.Errorf("limit 0.1 took %g steps", short)
	}
	for range 2 {
		if again := steps(0.1); again != short {
			t.Errorf("limit 0.1 took %g steps, then %g", short, again)
		}
	}
	if long := steps(0.5); long <= short {
		t.Errorf("limit 0.5 took %g steps, limit 0.1 took %g", long, short)
	}

	m, _ := hardModel()
	if r := solve(t, m, cpsat.Options{StepLimit: 1e-9}); r.Status() != cpsat.Unknown || r.Steps() <= 0 {
		t.Errorf("%v after %g steps, want Unknown after more than 0", r.Status(), r.Steps())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	if r, err := m.Solve(ctx, cpsat.Options{}); err != context.DeadlineExceeded || r.Steps() <= 0 {
		t.Errorf("%v, %v; want more than 0 steps and context.DeadlineExceeded", r, err)
	}
	if r, err := m.Solve(ctx, cpsat.Options{}); err != context.DeadlineExceeded || r.Steps() != 0 { // already ended
		t.Errorf("%v, %v; want 0 steps and context.DeadlineExceeded", r, err)
	}

	m, _ = coverModel(rand.New(rand.NewSource(3)), 10, 60)
	if r := solve(t, m, cpsat.Options{StepLimit: 0.5}); r.Status() != cpsat.Optimal || r.Steps() >= 0.5 {
		t.Errorf("%v after %g steps, want Optimal in fewer than 0.5", r.Status(), r.Steps())
	}
}

func TestTimeLimit(t *testing.T) {
	t.Parallel()
	m, _ := hardModel()
	start := time.Now()
	r := solve(t, m, cpsat.Options{TimeLimit: time.Second})
	if took := time.Since(start); r.Status() != cpsat.Feasible || took > 5*time.Second {
		t.Errorf("%v after %v", r.Status(), took)
	}
}

func TestGapLimit(t *testing.T) {
	t.Parallel()
	m, _ := hardModel()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r, err := m.Solve(ctx, cpsat.Options{GapLimit: 0.05})
	if err != nil || r.Status() != cpsat.Feasible {
		t.Fatalf("%v, %v; want a Feasible answer and no error", r, err)
	}
	bound, ok := r.Bound()
	if gap := float64(r.Total() - bound); !ok || gap <= 0 || gap > 0.05*math.Abs(float64(r.Total())) {
		t.Errorf("total %d, bound %d %v; want them at most 5%% apart", r.Total(), bound, ok)
	}

	// The README model. Its lowest total is proven, so the limit changes nothing.
	m = cpsat.NewModel()
	first, second, both := m.AddBool(), m.AddBool(), m.AddBool()
	m.AddEqual([]cpsat.Term{first.Times(1), both.Times(1)}, 1)
	m.AddEqual([]cpsat.Term{second.Times(1), both.Times(1)}, 1)
	m.Minimize([]cpsat.Term{first.Times(25), second.Times(17), both.Times(25)})
	if r := solve(t, m, cpsat.Options{GapLimit: 0.05}); r.Status() != cpsat.Optimal || r.Total() != 25 {
		t.Errorf("%v, total %d, want Optimal, 25", r.Status(), r.Total())
	}
}

func TestMaximizeStoppedEarly(t *testing.T) {
	t.Parallel()
	m, vars := hardModel()
	total := make([]cpsat.Term, len(vars))
	for i, v := range vars {
		total[i] = v.Times(int64(300 + 37*i%500))
	}
	m.Maximize(total)
	for _, o := range []cpsat.Options{{StepLimit: 0.1}, {StepLimit: 0.5}, {GapLimit: 0.05}, {StepLimit: 0.5, Workers: 2}} {
		r := solve(t, m, o)
		bound, ok := r.Bound()
		if r.Status() != cpsat.Feasible || !ok || r.Total() <= 0 || r.Total() > bound {
			t.Errorf("%+v: %v, total %d, bound %d %v; want Feasible and 0 < total <= bound", o, r.Status(), r.Total(), bound, ok)
		}
		if gap := float64(bound - r.Total()); o.GapLimit > 0 && gap > o.GapLimit*float64(r.Total()) {
			t.Errorf("%+v: total %d and bound %d are too far apart", o, r.Total(), bound)
		}
		var sum int64
		for i, v := range vars {
			value, _ := r.Value(v)
			sum += value * total[i].Times
		}
		if sum != r.Total() {
			t.Errorf("%+v: the values add up to %d, not %d", o, sum, r.Total())
		}
	}
}

// endsDuring is a context that has ended by the second time it is asked, but
// never stops the solve.
type endsDuring struct {
	context.Context
	asked bool
}

func (c *endsDuring) Err() error {
	if c.asked {
		return context.Canceled
	}
	c.asked = true
	return nil
}

func TestGapLimitBeforeContextEnds(t *testing.T) {
	t.Parallel()
	m, _ := hardModel()
	r, err := m.Solve(&endsDuring{Context: context.Background()}, cpsat.Options{GapLimit: 0.05})
	if err != nil || r.Status() != cpsat.Feasible {
		t.Errorf("%v, %v; want a Feasible answer and no error", r, err)
	}
}

// wantBestSoFar checks a result that came with a context error.
func wantBestSoFar(t *testing.T, r *cpsat.Result, v cpsat.Var) {
	t.Helper()
	if r == nil {
		t.Fatal("the result is nil")
	}
	_, hasValue := r.Value(v)
	bound, hasBound := r.Bound()
	switch r.Status() {
	case cpsat.Unknown:
		if hasValue || hasBound || r.Total() != 0 {
			t.Errorf("Unknown with an answer: %v %v %d", hasValue, hasBound, r.Total())
		}
	case cpsat.Feasible:
		if !hasValue || !hasBound || bound > r.Total() {
			t.Errorf("Feasible: value %v, bound %d %v, total %d", hasValue, bound, hasBound, r.Total())
		}
	default:
		t.Errorf("%v came with a context error", r.Status())
	}
}

func TestCancel(t *testing.T) {
	t.Parallel()
	m, vars := hardModel()
	for _, after := range []time.Duration{time.Millisecond, 50 * time.Millisecond, 500 * time.Millisecond} {
		ctx, cancel := context.WithCancel(context.Background())
		cancelled := make(chan time.Time, 1)
		time.AfterFunc(after, func() { cancelled <- time.Now(); cancel() })
		r, err := m.Solve(ctx, cpsat.Options{})
		if late := time.Since(<-cancelled); err != context.Canceled || late > time.Second {
			t.Errorf("cancelled after %v: %v, %v later", after, err, late)
		}
		wantBestSoFar(t, r, vars[0])
	}
}

func TestCancelledBeforeStart(t *testing.T) {
	m := cpsat.NewModel()
	v := m.AddInt(3, 9)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := m.Solve(ctx, cpsat.Options{})
	if err != context.Canceled || r == nil || r.Status() != cpsat.Unknown {
		t.Fatalf("%v, %v; want an Unknown result and context.Canceled", r, err)
	}
	wantBestSoFar(t, r, v)
	if r := solve(t, m, cpsat.Options{}); r.Status() != cpsat.Optimal { // still usable
		t.Error(r.Status())
	}
}

func TestDeadlineKeepsAnswer(t *testing.T) {
	t.Parallel()
	m, vars := hardModel()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r, err := m.Solve(ctx, cpsat.Options{})
	if err != context.DeadlineExceeded || r == nil || r.Status() != cpsat.Feasible || r.Total() >= 0 {
		t.Fatalf("%v, %v; want a Feasible answer and context.DeadlineExceeded", r, err)
	}
	wantBestSoFar(t, r, vars[0])
}

// Cancels close to the moment a solve ends, when stopping it is most delicate.
func TestCancelAtTheEnd(t *testing.T) {
	t.Parallel()
	const goroutines, solves = 3, 400
	m, lowest := coverModel(rand.New(rand.NewSource(3)), 10, 60)
	var group sync.WaitGroup
	var finished, stopped atomic.Int32
	for g := range goroutines {
		group.Go(func() {
			r := rand.New(rand.NewSource(int64(g)))
			for range solves {
				ctx, cancel := context.WithTimeout(context.Background(), time.Duration(r.Intn(8000))*time.Microsecond)
				result, err := m.Solve(ctx, cpsat.Options{})
				cancel()
				switch {
				case result == nil:
					t.Errorf("nil result with %v", err)
				case err == nil && result.Status() == cpsat.Optimal && result.Total() == lowest:
					finished.Add(1)
				case err == context.DeadlineExceeded && result.Status() == cpsat.Unknown:
					stopped.Add(1)
				case err == context.DeadlineExceeded && result.Status() == cpsat.Feasible && result.Total() >= lowest:
					stopped.Add(1)
				default:
					t.Errorf("%v, total %d, %v; lowest is %d", result.Status(), result.Total(), err, lowest)
				}
			}
		})
	}
	group.Wait()
	t.Logf("%d finished, %d stopped", finished.Load(), stopped.Load())
}

func TestSixAtOnce(t *testing.T) {
	t.Parallel()
	r := rand.New(rand.NewSource(11))
	type problem struct {
		model  *cpsat.Model
		lowest int64
	}
	problems := make(chan problem, 120)
	for i := range cap(problems) {
		items, sets := 12, 80
		if i%20 == 0 {
			items, sets = 15, 300
		}
		m, lowest := coverModel(r, items, sets)
		problems <- problem{m, lowest}
	}
	close(problems)
	var group sync.WaitGroup
	for range 6 {
		group.Go(func() {
			for p := range problems {
				// A solve that stops early must still be honest about its bound.
				short, err := p.model.Solve(context.Background(), cpsat.Options{StepLimit: 0.002})
				if err != nil {
					t.Error(err)
					continue
				}
				if bound, ok := short.Bound(); ok && (bound > p.lowest || short.Total() < p.lowest) {
					t.Errorf("stopped early: bound %d, total %d, lowest is %d", bound, short.Total(), p.lowest)
				}
				full, err := p.model.Solve(context.Background(), cpsat.Options{LinearizationLevel: 2})
				if err != nil {
					t.Error(err)
					continue
				}
				if p.lowest == math.MaxInt64 {
					if full.Status() != cpsat.Infeasible {
						t.Errorf("%v, want Infeasible", full.Status())
					}
				} else if bound, _ := full.Bound(); full.Status() != cpsat.Optimal || full.Total() != p.lowest || bound != p.lowest {
					t.Errorf("%v, total %d, bound %d, want %d", full.Status(), full.Total(), bound, p.lowest)
				}
			}
		})
	}
	group.Wait()
}

type ending struct {
	model   *cpsat.Model
	vars    []cpsat.Var
	options cpsat.Options
	timeout time.Duration // when the context ends; 0 is never
}

func (e ending) solve(log io.Writer) (*cpsat.Result, error) {
	ctx := context.Background()
	if e.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.timeout)
		defer cancel()
	}
	e.options.Log = log
	return e.model.Solve(ctx, e.options)
}

// endings returns a solve for each way that one can end.
func endings() map[string]ending {
	empty, simple, impossible, invalid := cpsat.NewModel(), cpsat.NewModel(), cpsat.NewModel(), cpsat.NewModel()
	x := simple.AddInt(0, 9)
	simple.Maximize([]cpsat.Term{x.Times(2)})
	impossible.AddEqual(nil, 1)
	invalid.AddInt(5, 2)
	hard, vars := hardModel()
	return map[string]ending{
		"empty model":        {model: empty},
		"best answer":        {model: simple, vars: []cpsat.Var{x}},
		"impossible model":   {model: impossible},
		"invalid model":      {model: invalid},
		"limit, no answer":   {model: hard, options: cpsat.Options{StepLimit: 1e-9}},
		"limit, an answer":   {model: hard, vars: vars, options: cpsat.Options{StepLimit: 0.2}},
		"stopped by context": {model: hard, timeout: 300 * time.Millisecond},
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("broken") }

func TestLog(t *testing.T) {
	t.Parallel()
	for name, e := range endings() {
		t.Run(name, func(t *testing.T) {
			var b bytes.Buffer
			r, err := e.solve(&b)
			if n := strings.Count(b.String(), "Starting CP-SAT solver"); n != 1 {
				t.Errorf("the log starts %d times, want once:\n%s", n, &b)
			}
			if e.timeout > 0 { // where it stops depends on the computer
				if err != context.DeadlineExceeded {
					t.Errorf("got %v, want context.DeadlineExceeded", err)
				}
				return
			}
			want := outcome(r, err, e.vars)
			for writer, log := range map[string]io.Writer{"no": nil, "a broken": brokenWriter{}} {
				r, err := e.solve(log)
				if got := outcome(r, err, e.vars); got != want {
					t.Errorf("with %s log:\n%s\nwith a log:\n%s", writer, got, want)
				}
			}
		})
	}
}

func outcome(r *cpsat.Result, err error, vars []cpsat.Var) string {
	if err != nil {
		return err.Error()
	}
	return fmt.Sprint(answer(r, vars), " steps ", r.Steps())
}

// CP-SAT prints past Go, so this reads the output of another copy of the test.
func TestLogPrintsNothing(t *testing.T) {
	t.Parallel()
	const child = "CPSAT_TEST_LOG"
	if os.Getenv(child) == "" {
		c := exec.Command(os.Args[0], "-test.run=^TestLogPrintsNothing$")
		c.Env = append(os.Environ(), child+"=1")
		if out, err := c.CombinedOutput(); err != nil || !strings.Contains(string(out), "before\nafter\n") {
			t.Errorf("%v, output:\n%s", err, out)
		}
		return
	}
	fmt.Println("before")
	for _, e := range endings() {
		e.solve(nil)
		e.solve(io.Discard)
	}
	fmt.Println("after")
}

func TestNoGoroutinesLeft(t *testing.T) { // not parallel, so nothing else is running
	m, _ := coverModel(rand.New(rand.NewSource(1)), 6, 15)
	before := runtime.NumGoroutine()
	for range 200 {
		solve(t, m, cpsat.Options{})
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("%d goroutines before, %d after", before, after)
	}
}

// An interrupt goes to the whole program, so this runs in another copy of it.
func TestInterrupt(t *testing.T) {
	t.Parallel()
	const child = "CPSAT_TEST_INTERRUPT"
	if os.Getenv(child) == "" {
		c := exec.Command(os.Args[0], "-test.run=^TestInterrupt$")
		c.Env = append(os.Environ(), child+"=1")
		if out, err := c.CombinedOutput(); err != nil || !strings.Contains(string(out), "interrupt seen, then Feasible") {
			t.Errorf("%v\n%s", err, out)
		}
		return
	}
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	time.AfterFunc(200*time.Millisecond, func() { syscall.Kill(os.Getpid(), syscall.SIGINT) })
	m, _ := hardModel()
	r := solve(t, m, cpsat.Options{TimeLimit: 2 * time.Second})
	select {
	case <-interrupts:
		fmt.Println("interrupt seen, then", r.Status())
	default:
		fmt.Println("no interrupt seen")
	}
}
