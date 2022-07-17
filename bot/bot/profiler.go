package main

import (
	"sort"
	"time"

	log "github.com/sirupsen/logrus"
)

type Profiler struct {
	env *Environment

	// previous checkpoint
	prevCheck string
	// previous timestamp
	prevTime time.Time
	// loop start timestamp
	loopStart time.Time
	// order in which checkpoints were inserted
	order []string
	// durations of each checkpoint
	durations     map[string][]time.Duration
	loopDurations []time.Duration
	// number of loops profiled
	loops int
}

func newProfiler(env *Environment) *Profiler {
	return &Profiler{
		env:           env,
		durations:     make(map[string][]time.Duration),
		loopDurations: make([]time.Duration, 0),
	}
}

// creates a checkpoint in time for profiling
func (p *Profiler) check(checkpoint string) {
	now := time.Now()

	if p.prevCheck != "" {
		if cur, ok := p.durations[p.prevCheck]; ok {
			// append the timed duration
			p.durations[p.prevCheck] = append(cur, now.Sub(p.prevTime))
		} else {
			// checkpoint doesn't exist yet, set up a new slice for the checkpoint
			p.durations[p.prevCheck] = make([]time.Duration, 0, p.env.config.maxTicks)
			// store the order of the checkpoints
			p.order = append(p.order, p.prevCheck)
		}
	} else {
		p.loopStart = now
	}

	p.prevCheck = checkpoint
	p.prevTime = now
}

func (p *Profiler) done() {
	// store the loop duration
	p.loopDurations = append(p.loopDurations, time.Since(p.loopStart))
	// restart the profiling loop
	p.check("")

	p.loops += 1
}

func (p *Profiler) printStats() {
	// check if there is any profiling data
	if p.loops == 0 {
		log.Warning("no loops profiled")
		return
	}

	log.Debugf("profiling data:")

	const tbl = "%-25v[%-10v%-10v%-10v]"

	// individual checkpoints
	for _, check := range p.order {
		dur := p.durations[check]

		// sort the durations
		sort.Slice(dur, func(i, j int) bool {
			return dur[i] < dur[j]
		})
		min := dur[0]
		med := dur[len(dur)/2]
		max := dur[len(dur)-1]

		log.Debugf(tbl, check+":", min, med, max)
	}

	// total loop timing
	sort.Slice(p.loopDurations, func(i, j int) bool {
		return p.loopDurations[i] < p.loopDurations[j]
	})

	// NOTE excluding very last loop timing because it's inaccurate
	p.loopDurations = p.loopDurations[:len(p.loopDurations)-1]

	min := p.loopDurations[0]
	med := p.loopDurations[len(p.loopDurations)/2]
	max := p.loopDurations[len(p.loopDurations)-1]

	log.Infof(tbl, "total timing:", min, med, max)
}
