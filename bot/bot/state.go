package main

import (
	mapset "github.com/deckarep/golang-set/v2"
)

type Position struct {
	x, y int
}

type ScoutTower struct {
	id  string
	pos Position
}

type ResourceNode struct {
	id  string
	rsc ResourceType
	pos Position
	// number of resources left to retrieve
	amount int
	// number of units currently occupying the node
	currentUnits int
	// amount of resource retrieved per unit sent to node
	reward int
	// number of ticks needed to retrieve resource
	workTime int
	// rate at which resource is regenerated
	regenRate int
}

type State struct {
	// state tick
	tick int
	// current tier level
	tier int
	// total bot population
	population int
	// units available for performing actions
	availableUnits int
	// current resources
	rsc map[ResourceType]int
	// scouted scout towers
	scoutTowers []ScoutTower
	// resource nodes
	resources []ResourceNode
	// available nodes
	available map[Position]string
	// already claimed territory
	claimed mapset.Set[Position]
}
