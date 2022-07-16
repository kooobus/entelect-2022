package main

import (
	"math"

	mapset "github.com/deckarep/golang-set/v2"
)

type Action struct {
	Type   ActionType `json:"type"`
	Target string     `json:"id"`
	Units  int        `json:"units"`
}

type Bot struct {
	id  string
	pos Position

	state *State
	// already scouted towers
	scouted mapset.Set[string]
}

// returns a new bot to use
func newBot() *Bot {
	return &Bot{
		scouted: mapset.NewSet[string](),
	}
}

func (b *Bot) updateState(s *State) {
	b.state = s
	// TODO action tracking
	// TODO pending resource calculation
}

// returns the id of the next closest unscouted tower
func (b *Bot) nextTower() (string, bool) {
	// get all the towers that we haven't scouted yet
	towers := make([]ScoutTower, 0)
	for _, tower := range b.state.scoutTowers {
		if !b.scouted.Contains(tower.id) {
			towers = append(towers, tower)
		}
	}

	// if there are no towers left, return
	if len(towers) == 0 {
		return "", false
	}

	// find the closest tower
	min := -1
	minDist := math.MaxInt
	for i, tower := range towers {
		dist := tower.pos.distance(b.pos)
		if dist < minDist {
			min = i
			minDist = dist
		}
	}

	return towers[min].id, true
}

func (b *Bot) getActions() []Action {
	// queued actions are stored here
	todo := make([]Action, 0)
	// units gets updated as actions are queued
	// engine can send a negative amount of available units
	units := b.state.availableUnits
	if units < 0 {
		units = 0
	}

	// queues an action on the todo list and updates available units
	addAction := func(action Action) {
		todo = append(todo, action)
		units -= action.Units
	}

	// PRIORITY 2: scouting
	for tower, ok := b.nextTower(); (units > 0) && ok; tower, ok = b.nextTower() {
		addAction(Action{
			Type:   Scout,
			Target: tower,
			Units:  1,
		})

		b.scouted.Add(tower)
	}

	return todo
}
