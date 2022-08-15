package main

import (
	mapset "github.com/deckarep/golang-set/v2"
)

type Environment struct {
	config   *Config
	bot      *Bot
	profiler *Profiler

	// used to detect skipped ticks - sets are used on the off chance that
	// ticks didn't arrive in order
	received mapset.Set[int]
	covered  mapset.Set[int]
}
