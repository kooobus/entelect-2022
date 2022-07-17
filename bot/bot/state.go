package main

import (
	"encoding/json"
	"math"
	"sort"

	mapset "github.com/deckarep/golang-set/v2"
	"github.com/tidwall/gjson"
)

type Position struct {
	x, y int
}

// calculates distance from one position to another
func (p *Position) distance(other Position) int {
	dx := p.x - other.x
	dy := p.y - other.y

	return int(math.RoundToEven(math.Sqrt(float64(dx*dx + dy*dy))))
}

type ScoutTower struct {
	id  string
	pos Position
}

type ResourceNode struct {
	rtype ResourceType
	pos   Position
	// number of resources left to retrieve
	amount int
	// maximum number of units allowed at the node
	maxUnits int
	// number of units currently occupying the node
	currentUnits int
	// amount of resource retrieved per unit sent to node
	reward int
	// number of ticks needed to retrieve resource
	workTime int
	// rate at which resource is regenerated
	regenRate int

	// calculated parameters
	duration      int
	rewardPerTick float64
}

// calculates various parameters for the resource node
func (r *ResourceNode) calcParameters(env *Environment) {
	r.duration = r.pos.distance(env.bot.pos) + r.workTime + 1
	r.rewardPerTick = float64(r.reward) / float64(r.duration)
}

// returns the building type which will buff this resource node, if ok == false
// this resource doesn't have a buff building
func (r *ResourceNode) buffBuilding() (BuildingType, bool) {
	ok := true
	building := Base

	switch r.rtype {
	case Food:
		building = FarmersGuild
	case Wood:
		building = LumberMill
	case Stone, Gold:
		building = Quarry
	default:
		ok = false
	}

	return building, ok
}

// returns the available slots, taking into account how much of the node is left
func (r *ResourceNode) slotsAvailable() int {
	avail := r.maxUnits - r.currentUnits
	if left := r.amount/r.reward - r.currentUnits; left < avail {
		avail = left
	}

	// limit negative values
	if avail < 0 {
		return 0
	}

	return avail
}

// maps strings to resource types
var strToResource = map[string]ResourceType{
	"wood":  Wood,
	"food":  Food,
	"stone": Stone,
	"gold":  Gold,
	"heat":  Heat,
}

// set of all positions on the map, used to calculate unclaimed positions -
// updated once map size is received
var allPositions = mapset.NewSet[Position]()

// action currently queued to be executed by the engine
type PendingAction struct {
	// action type
	atype ActionType
	// target node id
	target string
	// tick the action was received
	startTick int
	// number of units allocated to the action
	units int
}

type State struct {
	// global stuff

	// state tick
	tick int
	// scout towers
	scoutTowers []ScoutTower
	// resource nodes
	resources map[string]*ResourceNode
	// resource positions for territory calculations
	rscPositions map[ResourceType]mapset.Set[Position]
	// resources ordered by their reward per ticks
	rscOrdering map[ResourceType][]string
	// available nodes
	available map[Position]string
	// already claimed territory (all bots)
	claimed mapset.Set[Position]
	// unclaimed positions (entire map)
	unclaimed mapset.Set[Position]

	// bot attributes

	// current tier level
	tier int
	// current resources
	rsc map[ResourceType]int
	// total bot population
	population int
	// units available for performing actions
	availableUnits int
	// count of each building type
	bldCount map[BuildingType]int
	// pending actions
	pending []PendingAction
	// pending resources gathered
	pendingRsc map[ResourceType]float64
	// claimed territory (this bot)
	territory mapset.Set[Position]
	// count of each action type being performed
	actionCount map[ActionType]int
	// count of each resource type being retrieved
	rscActionCount map[ResourceType]int
}

func parseState(env *Environment, rawState json.RawMessage) State {
	s := State{}

	// parse the raw message as json
	raw := gjson.ParseBytes(rawState)
	world := raw.Get("world.map")

	// meta info about the world
	env.profiler.check("state:meta")
	s.tick = int(raw.Get("world.currentTick").Int())

	// scout towers
	env.profiler.check("state:towers")
	towers := world.Get("scoutTowers").Array()
	s.scoutTowers = make([]ScoutTower, len(towers))

	for i, tower := range towers {
		s.scoutTowers[i] = ScoutTower{
			id: tower.Get("id").String(),
			pos: Position{
				x: int(tower.Get("position.x").Int()),
				y: int(tower.Get("position.y").Int()),
			},
		}
	}

	// resource nodes
	// TODO verify
	env.profiler.check("state:resources")
	s.resources = make(map[string]*ResourceNode)
	s.rscPositions = make(map[ResourceType]mapset.Set[Position])

	for _, rsc := range []ResourceType{Wood} {
		s.rscPositions[rsc] = mapset.NewSet[Position]()
	}

	for _, rsc := range world.Get("nodes").Array() {
		rtype := ResourceType(rsc.Get("type").Int())
		pos := Position{
			x: int(rsc.Get("position.x").Int()),
			y: int(rsc.Get("position.y").Int()),
		}

		s.resources[rsc.Get("id").String()] = &ResourceNode{
			rtype:        rtype,
			pos:          pos,
			amount:       int(rsc.Get("amount").Int()),
			maxUnits:     int(rsc.Get("maxUnits").Int()),
			currentUnits: int(rsc.Get("currentUnits").Int()),
			reward:       int(rsc.Get("reward").Int()),
			workTime:     int(rsc.Get("workTime").Int()),
			regenRate:    int(rsc.Get("regenerationRate").Int()),
		}

		// if tracking this resource type's positions, add it
		if val, ok := s.rscPositions[rtype]; ok {
			val.Add(pos)
		}
	}

	// available nodes
	env.profiler.check("state:available")
	s.available = make(map[Position]string)
	for _, node := range world.Get("availableNodes").Array() {
		pos := Position{
			x: int(node.Get("position.x").Int()),
			y: int(node.Get("position.y").Int()),
		}

		s.available[pos] = node.Get("id").String()
	}

	// iterate through all the bot states and parse the relevant bits
	env.profiler.check("state:bot")
	s.claimed = mapset.NewSet[Position]()
	for _, rawBot := range raw.Get("bots").Array() {
		// convert bot's territory to set
		territory := mapset.NewSet[Position]()
		for _, pos := range rawBot.Get("territory").Array() {
			territory.Add(Position{
				x: int(pos.Get("x").Int()),
				y: int(pos.Get("y").Int()),
			})
		}

		// add to the total claimed set
		s.claimed = s.claimed.Union(territory)

		// rest of the stuff is for this bot only
		if rawBot.Get("id").String() != env.bot.id {
			continue
		}

		// check if the bot's position has been set yet
		if env.bot.pos == (Position{}) {
			env.bot.pos = Position{
				x: int(rawBot.Get("baseLocation.x").Int()),
				y: int(rawBot.Get("baseLocation.y").Int()),
			}
		}

		// parse various basic attrs of bot's state
		s.tier = int(rawBot.Get("currentTierLevel").Int())
		s.population = int(rawBot.Get("population").Int())
		s.availableUnits = int(rawBot.Get("availableUnits").Int())
		s.territory = territory

		s.rsc = make(map[ResourceType]int)
		for _, r := range []string{"wood", "food", "stone", "gold", "heat"} {
			s.rsc[strToResource[r]] = int(rawBot.Get(r).Int())
		}

		// count each type of building
		s.bldCount = make(map[BuildingType]int)
		for _, b := range rawBot.Get("buildings").Array() {
			s.bldCount[BuildingType(b.Get("type").Int())]++
		}

		// parse the currently pending actions
		pending := rawBot.Get("actions").Array()
		s.pending = make([]PendingAction, len(pending))
		s.actionCount = make(map[ActionType]int)
		s.rscActionCount = make(map[ResourceType]int)

		for i, rawAction := range pending {
			action := PendingAction{
				atype:     ActionType(rawAction.Get("actionType").Int()),
				target:    rawAction.Get("targetNodeId").String(),
				startTick: int(rawAction.Get("tickReceived").Int()),
				units:     int(rawAction.Get("numberOfUnits").Int()),
			}

			// update the action count
			s.actionCount[action.atype] += action.units

			// update the resource count
			// NOTE campers won't have a linked resource, so we need to
			// explicitly check for them
			if rsc, ok := s.resources[action.target]; ok {
				s.rscActionCount[rsc.rtype] += action.units
			} else if action.atype == StartCampfire {
				s.rscActionCount[Heat] += action.units
			}

			s.pending[i] = action
		}
	}

	// remove depleted resource nodes and add building buffs where necessary
	env.profiler.check("state:resources:post")
	for id, rsc := range s.resources {
		// if the resource node is depleted, remove it from the list of resources
		if rsc.amount < rsc.reward {
			delete(s.resources, id)
			continue
		}

		// check resource has a buff building
		if bld, ok := rsc.buffBuilding(); ok {
			// check resource is in the bot's territory
			if s.territory.Contains(rsc.pos) {
				// increase the reward by the buff building bonus
				rsc.reward += s.bldCount[bld] * env.config.buildings[bld].bonus
			}
		}

		// update the node's calculated parameters
		rsc.calcParameters(env)
	}

	// sort each resource type by their reward per tick values
	// TODO verify
	env.profiler.check("state:resources:order")
	rscNodeTypes := []ResourceType{Food, Wood, Stone, Gold}

	// sort the resources into their different types
	s.rscOrdering = make(map[ResourceType][]string)
	for _, rsc := range rscNodeTypes {
		s.rscOrdering[rsc] = make([]string, 0)
	}

	for id, rsc := range s.resources {
		s.rscOrdering[rsc.rtype] = append(s.rscOrdering[rsc.rtype], id)
	}

	// now sort each resource type by their reward
	for _, rsc := range s.rscOrdering {
		sort.Slice(rsc, func(i, j int) bool {
			// higher reward should be first, so swapping order here
			return s.resources[rsc[j]].rewardPerTick < s.resources[rsc[i]].rewardPerTick
		})
	}

	// calculate the pending resources
	env.profiler.check("state:resources:pending")
	s.pendingRsc = make(map[ResourceType]float64)
	cfReward := float64(env.config.campfire.reward) / float64(env.config.campfire.workTime+1)

	for _, a := range s.pending {
		ticks := s.tick - a.startTick

		if a.atype == StartCampfire {
			s.pendingRsc[Heat] += float64(ticks*a.units) * cfReward
		} else if rsc, ok := s.resources[a.target]; ok {
			s.pendingRsc[rsc.rtype] += float64(ticks*a.units) * rsc.rewardPerTick
		}
	}

	// calculate all the unclaimed positions
	env.profiler.check("state:unclaimed")
	s.unclaimed = allPositions.Difference(s.claimed)

	return s
}
