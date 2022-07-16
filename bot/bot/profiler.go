package main

import (
	"time"
)

type Profiler struct {
	env *Environment

	// previous checkpoint
	prevCheck string
	// previous timestamp
	prevTime time.Time
	// order in which checkpoints were inserted
	order []string
	// durations of each checkpoint
	durations map[string][]time.Duration

	// max ticks value from the config to reserve the correct capacity upfront
	maxTicks int
}

func newProfiler() *Profiler {
	return &Profiler{
		durations: make(map[string][]time.Duration),
	}
}

func (p *Profiler) updateConfig(config *Config) {
	p.maxTicks = config.maxTicks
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
			p.durations[p.prevCheck] = make([]time.Duration, 0, p.maxTicks)
			// store the order of the checkpoints
			p.order = append(p.order, checkpoint)
		}
	}

	p.prevCheck = checkpoint
	p.prevTime = now
}

func (p *Profiler) done() {
	// restart the profiling loop
	p.check("")
}
