# share

this is how heavy work keeps to its part of the machine. it is the
`--share N` and the idler that `doc/verbs.md` describes, made so a
library or a daemon can use them as well as a verb. the CPU workload check runs through the consuming tool’s declarations.

## the rule

work that can hold a core is handed a share and keeps to it. a share of
0.25 uses a quarter of one core's time; a share of 2 uses two cores.
the work calls its idler once per unit of work, and the idler sleeps in
proportion, so the work and its sleep together keep the share. that is
backoff. nice only reorders.

## the parts

    package share

    // Share is how much of one core's time work may take: above none,
    // and no more than the machine's cores. Its fields are private, so
    // only New makes one.
    type Share struct{ ... }

    // New validates the requested core count. It returns nil and an error
    // for zero, negative, NaN or more cores than the machine provides.
    func New(cores float64) (*Share, error)

    // Workers is how many workers the share runs: its cores, rounded
    // up. Each is how much of a core each of them takes.
    func (Share) Workers() int
    func (Share) Each() float64

    // Idler holds one worker to its part of a core. It is one worker's,
    // not shared between goroutines.
    func (Share) Idler() *Idler

    // Begin is called before each unit of work, and the work runs only
    // if it gives no error. It refuses an idler whose share New did not
    // make, so no unit runs unpaced, and marks where the unit starts:
    // the idler measures only from here, so a wait in a queue, a
    // previous task or a read off the network is never counted as work.
    func (*Idler) Begin() error

    // Idle is called after each unit of work. It sleeps so the work
    // since its Begin, with the sleep, keeps the worker's part: the
    // work's time times (1 - part) / part. Nothing carries from one
    // unit to the next, so a long wait never becomes sleep owed.
    //
    // A cancelled context ends the sleep at once, and Idle gives the
    // context's error. Idle without a Begin before it is refused.
    //
    // A wait that would pass the longest Duration, some 292 years, is
    // held at it: a share too small to be of use waits until its context
    // is done, and never wraps to a wait that ends at once.
    func (*Idler) Idle(ctx context.Context) error

and in pzm, a verb's call holds the share pzm read from `--share`:

    // Share is the share this call runs at: --share, or one core when it
    // is not given. A verb that is not heavy has the zero share, under
    // which no work begins. Engine code is handed this value.
    func (Call) Share() share.Share

## none, and the zero value

- a share of none is refused by New: work that may take no time cannot
  run, and saying so is the caller's job, not a pause pzm invents.
- the zero value, `share.Share{}`, was not made by New and is not a
  share. its Idler's Begin refuses before the first unit, with an error
  that says so, and so does Idle. no unit of it runs: a forgotten share
  fails, it does not take a core.

## what pacing assumes about workers

- a worker is one goroutine doing cpu work between Begin and Idle.
- Workers is how many workers the share allows, not a reason to raise
  `GOMAXPROCS`. a cap set lower, as game's two, is kept: the workers share
  fewer threads and the work goes slower, never harder.
- each unit of work is short beside a second, so the pacing is smooth;
  a unit of minutes keeps its share only on average, and late.
- Workers is the cores rounded up, each at Each: a share of 2.5 is three
  workers at five sixths of a core.
- the idler paces only its own goroutine. threads made by cgo or native
  code, and the gpu, are outside it: azazel measures and supervises
  those, and pzm does not claim them.

## who makes a share

- a verb: pzm reads `--share` once, refuses one that cannot be, and the
  verb hands `call.Share()` to its work. no other parser.
- a daemon or a library: `share.New(n)`. a grant from
  game's lanes, or from azazel's admission, is a number of cores; it
  becomes a share by New, and the work below takes the Share, never a
  string.

## how it is held to it

Supply one pzm.CPUWorkload for each heavy verb in tool.Examples. Use a
disposable fixture with enough work to consume at least 100 ms of process
CPU. The checker dispatches the actual handler with --share=0.25, requires a
completed unit from the assigned idler, and measures user plus system CPU
divided by elapsed time. Above 0.30 core fails. The 0.05 allowance accommodates
Go runtime activity and accounting jitter. Run this test in its own process
without unrelated goroutines spending CPU. On supported Unix systems, CPU used by child processes that the handler
waits for also counts. Windows measures the current process. Detached children
and GPU work need independent supervision.

    err := tool.Examples(os.DirFS("."), pzm.NewCPUWorkload("grind", fixtureArgs...))

A verb that runs until a person ends it, and a verb whose heavy work runs
in another process it waits on, say so in their facts. The check holds each
as [facts](facts.md) says.

## not here

- which share a lane or azazel grants: that is the granter's, not pzm's.
- memory. a share is time on a core; what a job may hold in memory is
  azazel's admission and its watcher.

The duration clamp needs a boundary test on both arm64 and amd64. Converting
an out-of-range floating-point duration has an architecture-dependent result.
On darwin/arm64, removing the clamp or changing its inclusive comparison can
still produce the expected maximum. Both changes fail the existing boundary
test on darwin/amd64. On an Apple Silicon host with Rosetta, run
`GOARCH=amd64 go test -count=1 ./share -run '^TestTheHoldBeginsAtTheEdge$'`
as well as the native test.
