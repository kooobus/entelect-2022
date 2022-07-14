package main

import (
	"fmt"
	mapset "github.com/deckarep/golang-set/v2"
)

var _ = fmt.Printf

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
	// global stuff

	// state tick
	tick int
	// scout towers
	scoutTowers []ScoutTower
	// resource nodes
	resources []ResourceNode

	// bot attributes

	// current tier level
	tier int
	// current resources
	rsc map[ResourceType]int
	// total bot population
	population int
	// units available for performing actions
	availableUnits int
	// available nodes
	available map[Position]string
	// already claimed territory
	claimed mapset.Set[Position]
}

func (s *State) parse(rawState map[string]interface{}) {
	s.tick = int(rawState["currentTick"].(float64))

	worldMap := rawState["map"].(map[string]interface{})

	// scout tower parsing
	towers := worldMap["scoutTowers"].(map[string]interface{})
	s.scoutTowers = make([]ScoutTower, 0, len(towers))
	// for tower := range towers {
	// 	pos = tower["position"].(map[string]interface{})
	// 	s.scoutTowers = append(s.scoutTowers, ScoutTower{
	// 		id: tower["id"]
}
