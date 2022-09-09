package main

import (
	"container/heap"
	"fmt"
	"math"
	"os"
	"sort"
	"time"

	mapset "github.com/deckarep/golang-set/v2"
	log "github.com/sirupsen/logrus"
)

// used in campfire actions
const emptyUUID = "00000000-0000-0000-0000-000000000000"

type Action struct {
	Type   ActionType `json:"type"`
	Target string     `json:"id"`
	Units  int        `json:"units"`
}

// a tracked instance of a specific action category currently being executed
type TrackedActionCategory struct {
	category ActionCategory
	units    int
	endTick  int
}

// implements the interface required for heap.Interfacace and sort.Interface
type CategoryQueue []TrackedActionCategory

// implement sort.Interface (length, comparison and swap)
func (q CategoryQueue) Len() int           { return len(q) }
func (q CategoryQueue) Less(i, j int) bool { return q[i].endTick < q[j].endTick }
func (q CategoryQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }

// push an item to the last position on the list
func (q *CategoryQueue) Push(x any) { *q = append(*q, x.(TrackedActionCategory)) }

// pop and return the last element of the list
func (q *CategoryQueue) Pop() any {
	old := *q
	n := len(old)
	x := old[n-1]
	*q = old[:n-1]
	return x
}

type Bot struct {
	env *Environment

	id  string
	pos Position

	trackers struct {
		rsc        *Tracker[ResourceType, int]
		minRsc     *Tracker[ResourceType, int]
		pendingRsc *Tracker[ResourceType, float64]
		remainRsc  *Tracker[ResourceType, int]
		population *Tracker[string, int]
		actions    *Tracker[ActionType, int]
		rscActions *Tracker[ResourceType, int]
		categories *Tracker[ActionCategory, int]
		edges      *Tracker[string, int]
	}

	state *State
	// available units for the tick
	available int
	// queued actions for the tick
	todo []Action
	// currently active action category
	category ActionCategory
	// keeps track of queued distributed units
	nodeAlloc map[string]int
	// holds the final calculated resource spending budget
	finalBudget map[ResourceType]int
	// current and next tier
	tier, nextTier PopulationTier
	// min-heap of tracked action categories
	catQueue CategoryQueue
	// counts of each type of category currently being executed
	categories map[ActionCategory]int
	// flag to indicate if we're currently burning for extra heat, used for hysteresis
	burning bool
}

// returns a new bot to use
func newBot(env *Environment) *Bot {
	bot := &Bot{
		env:        env,
		categories: make(map[ActionCategory]int),
	}

	// current resources
	bot.trackers.rsc = newTracker[ResourceType, int](env, RESOURCES, RESOURCES_STR)
	// calculated minimum resources
	bot.trackers.minRsc = newTracker[ResourceType, int](env, RESOURCES, RESOURCES_STR)
	bot.trackers.pendingRsc = newTracker[ResourceType, float64](env, RESOURCES, RESOURCES_STR)
	bot.trackers.remainRsc = newTracker[ResourceType, int](env, RESOURCES, RESOURCES_STR)
	bot.trackers.rscActions = newTracker[ResourceType, int](env, RESOURCES, RESOURCES_STR)
	// population characteristics
	pop := []string{"POPULATION", "AVAILABLE", "POST_AVAILABLE"}
	bot.trackers.population = newTracker[string, int](env, pop, pop)
	// executing actions
	bot.trackers.actions = newTracker[ActionType, int](env, ACTIONS, ACTIONS_STR)
	// action categories
	bot.trackers.categories = newTracker[ActionCategory, int](env, CATEGORIES, CATEGORIES_STR)
	// edge tracking
	edges := []string{"INNER", "OUTER"}
	bot.trackers.edges = newTracker[string, int](env, edges, edges)

	return bot
}

func (b *Bot) exportTrackers() {
	// read the main export directory from the env variables
	dir := os.Getenv("TRACKERS")
	if dir == "" {
		// if TRACKERS is not defined, don't export anything
		return
	}

	// create the trackers directory
	dir = fmt.Sprintf("%v/%v-%v", dir, time.Now().Format("01-02-15-04"), b.id)
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		log.Warningf("unable to create trackers dir, not exporting")
		return
	}

	// export all the trackers
	b.trackers.rsc.export(dir + "/rsc")
	b.trackers.minRsc.export(dir + "/min-rsc")
	b.trackers.pendingRsc.export(dir + "/pending-rsc")
	b.trackers.remainRsc.export(dir + "/remaining-rsc")
	b.trackers.rscActions.export(dir + "/rsc-actions")
	b.trackers.population.export(dir + "/population")
	b.trackers.actions.export(dir + "/actions")
	b.trackers.categories.export(dir + "/categories")
	b.trackers.edges.export(dir + "/edges")
}

func (b *Bot) updateState(s *State) {
	b.state = s

	// remove tracked actions that are finished
	for (len(b.catQueue) > 0) && b.catQueue[0].endTick <= s.tick {
		heap.Pop(&b.catQueue)
	}

	// calculate the units in each category
	b.categories = make(map[ActionCategory]int)
	for _, action := range b.catQueue {
		b.categories[action.category] += action.units
	}

	// update the defence category to include the units currently occupying a
	// node
	b.categories[Defence] += s.occupierCount
}

// returns the id of the next closest unscouted tower
func (b *Bot) nextTower(done []string) (string, bool) {
	// get all the towers that we haven't scouted yet
	towers := make([]string, 0)
	for id, tower := range b.state.scoutTowers {
		if tower.scouted {
			continue
		}

		// check if we haven't already marked this tower for scouting in this
		// tick
		found := false
		for _, target := range done {
			if target == id {
				found = true
				break
			}
		}

		if found {
			continue
		}

		// check if there isn't already a pending action to scout this tower
		found = false
		for _, action := range b.state.pending {
			if action.target == id {
				found = true
				break
			}
		}

		if found {
			continue
		}

		// tower hasn't been scouted or marked for scouting, add it to the list
		towers = append(towers, id)
	}

	// if there are no towers left, return
	if len(towers) == 0 {
		return "", false
	}

	// find the closest tower
	min := ""
	minDist := math.MaxInt
	for _, id := range towers {
		tower := b.state.scoutTowers[id]
		dist := tower.pos.distance(b.pos)
		if dist < minDist {
			min = id
			minDist = dist
		}
	}

	return min, true
}

// calculates the needed resources to sustain the given growth for the given
// number of rounds
func (b *Bot) rscRequired(rounds int, rsc ResourceType, growth float64) int {
	// float64 because we're going to be working with floats mostly
	pop := float64(b.state.population)

	// retrieve settings for the calculation
	popChange := b.env.config.tiers[b.state.tier].popChange
	consumption := b.env.config.consumption[rsc]
	surplus := b.env.config.surplus[rsc]

	// calculate population multiplier needed to achieve target growth
	popMul := (growth-popChange.min)/(popChange.max-popChange.min) - 0.5

	needed := 0.0
	for i := 0; i < rounds; i++ {
		// add consumption
		needed += math.Ceil(pop * consumption)

		// increase population by target growth
		if i < rounds-1 {
			pop += math.Ceil(pop * growth)
		}
	}

	// if this resource has a surplus requirement, add it here (only the last
	// round's surplus is needed)
	if surplus > 0 {
		// add another round of consumption (engine does this in its calculation)
		needed += math.Ceil(pop * consumption)
		// add surplus needed to reach target growth
		needed += math.Ceil(popMul * pop / surplus)
	}

	return int(math.Ceil(needed))
}

// calculates a reasonable average reward per tick per unit for the given
// resource type. becomes inaccurate in end-game where many nodes are being
// mined concurrently
func (b *Bot) avgReward(rsc ResourceType) float64 {
	// campfire reward is always constant
	if rsc == Heat {
		return float64(b.env.config.campfire.reward) / float64(b.env.config.campfire.workTime+1)
	}

	// calculate the mean reward for the current top 3 nodes
	const nodeCount = 3
	end := len(b.state.rscOrdering[rsc])
	if end > nodeCount {
		end = nodeCount
	}

	nodes := b.state.rscOrdering[rsc][:end]
	if len(nodes) == 0 {
		return 0.0
	}

	rwd := 0.0
	for _, node := range nodes {
		rwd += b.state.resources[node].rewardPerTick
	}

	return rwd / float64(len(nodes))
}

// calculates how much additional units needs to be deployed to reach the given
// resource targets in the given number of ticks
func (b *Bot) unitsRequired(targets map[ResourceType]int, ticks int) map[ResourceType]int {
	units := make(map[ResourceType]int)

	for rsc, target := range targets {
		units[rsc] = 0

		// if there is no resources of this type discovered/left, ignore it
		if (rsc != Heat) && (len(b.state.rscOrdering[rsc]) == 0) {
			continue
		}

		// calculate shortfall from the target, taking into account pending
		// resources
		shortfall := float64(target-b.state.rsc[rsc]) - b.state.pendingRsc[rsc]

		// if the shortfall is negative it means we don't need any additional
		// units
		if shortfall < 0 {
			continue
		}

		// calculate the average reward per tick per unit
		rwd := b.avgReward(rsc)

		// calculate the number of units that should be actively busy
		units[rsc] = int(math.Ceil(shortfall / rwd / float64(ticks)))
		// substract all the currently busy units
		units[rsc] -= b.state.rscActionCount[rsc]

		// limit the units to zero
		if units[rsc] < 0 {
			units[rsc] = 0
		}
	}

	return units
}

// calculates how much rounds are left until we reach the next pop tier,
// assuming maximum growth each round
func (b *Bot) roundsUntilNextTier() int {
	pop := b.state.population
	tier := b.env.config.tiers[b.state.tier]

	// starting rounds at -1 so that if we reach the next tier in this rounds
	// we return 0
	rounds := -1
	for pop < tier.maxPop {
		pop += int(math.Ceil(float64(pop) * tier.popChange.max))
		rounds += 1
	}

	return rounds
}

// calculates approximately how much non-regen resources are left on the map in
// the bot's territory
// TODO use rolling minimum
func (b *Bot) calcRemainingRsc() map[ResourceType]int {
	left := make(map[ResourceType]int)

	for _, rsc := range b.state.resources {
		size := b.env.config.regionSize

		// these resources are considered rare and might not be found inside
		// the bot's region, so use an extended region size for them
		if rsc.rtype == Gold || rsc.rtype == Stone {
			size *= 2
		}

		pos := &rsc.pos

		xmin := b.pos.x - size
		xmax := b.pos.x + size

		ymin := b.pos.y - size
		ymax := b.pos.y + size

		// check if the resource is inside our region
		if pos.x >= xmin && pos.x <= xmax && pos.y >= ymin && pos.y <= ymax {
			// calculate how much of the resource is left
			// NOTE being conservative and ignoring the fact that other bots
			// might have a lower reward for resources inside our territory
			if amount := rsc.amount - (rsc.reward * rsc.currentUnits); amount > 0 {
				left[rsc.rtype] += amount
			}
		}
	}

	return left
}

func (b *Bot) buildSquare(bld BuildingType, pos Position) mapset.Set[Position] {
	square := mapset.NewSet[Position]()
	size := b.env.config.buildings[bld].territory

	xmin := pos.x - size
	if xmin < 0 {
		xmin = 0
	}

	xmax := pos.x + size
	if xmax >= b.env.config.mapSize {
		xmax = b.env.config.mapSize - 1
	}

	ymin := pos.y - size
	if ymin < 0 {
		ymin = 0
	}

	ymax := pos.y + size
	if ymax >= b.env.config.mapSize {
		ymax = b.env.config.mapSize - 1
	}

	for x := xmin; x <= xmax; x++ {
		for y := ymin; y <= ymax; y++ {
			square.Add(Position{
				x: x,
				y: y,
			})
		}
	}

	return square
}

// adds an action to the todo queue and category tracker
func (b *Bot) addAction(action Action) {
	b.todo = append(b.todo, action)
	b.available -= action.Units

	// calculate the duration of the action
	duration := 0
	switch action.Type {
	case Scout:
		duration = b.pos.distance(b.state.scoutTowers[action.Target].pos)
		duration += b.env.config.scoutTime + 1
	case Mine, Farm, Lumber:
		duration = b.state.resources[action.Target].duration
	case StartCampfire:
		duration = b.env.config.campfire.workTime + 1
	case BuildQuarry, BuildFarmersGuild, BuildLumberMill, BuildOutpost, BuildRoad:
		duration = b.pos.distance(b.state.availableNodes[action.Target])
		duration += b.env.config.buildings[BuildingType(action.Type)].buildTime + 1
	case OccupyLand, LeaveLand:
		duration = b.pos.distance(b.state.landPositions[action.Target]) + 1
	default:
		log.Warningf("unhandled action type %+v", action.Type)
	}

	// add the action to the category queue
	heap.Push(&b.catQueue, TrackedActionCategory{
		category: b.category,
		units:    action.Units,
		endTick:  b.state.tick + duration,
	})

	// update the categories counter so that tracking is accurate
	b.categories[b.category] += action.Units
}

// distributes units to gather the given resource
func (b *Bot) gatherResource(rsc ResourceType, units int) {
	// limit units to the maximum available
	if units > b.available {
		units = b.available
	}

	// if there is no more units available, don't queue any actions
	if units <= 0 {
		return
	}

	if rsc == Heat {
		b.addAction(Action{
			Type:   StartCampfire,
			Target: emptyUUID,
			Units:  units,
		})
	} else {
		var action ActionType

		switch rsc {
		case Food:
			action = Farm
		case Wood:
			action = Lumber
		case Stone, Gold:
			action = Mine
		}

		// iterate through the resource nodes in order of reward per tick
		for _, nodeID := range b.state.rscOrdering[rsc] {
			node := b.state.resources[nodeID]
			slots := node.slotsAvailable() - b.nodeAlloc[nodeID]

			// if there's no more slots available, skip this resource
			if slots <= 0 {
				continue
			}

			// calculate how much units to send
			send := units
			if units > slots {
				send = slots
			}

			// queue the action
			b.addAction(Action{
				Type:   action,
				Target: nodeID,
				Units:  send,
			})

			// stop distributing once target units have been reached
			if units -= send; units <= 0 {
				break
			}
		}
	}
}

func (b *Bot) capUnits(category ActionCategory, fraction float64) int {
	budget := int(float64(b.state.population) * fraction)
	budget -= b.categories[category]

	if budget < 0 {
		budget = 0
	}

	if b.available < budget {
		return b.available
	}

	return budget
}

// calculates how much units are required to reach a certain pressure given the
// node position. calculations are from Models/Land.cs
func (b *Bot) pressureUnits(pos Position, pressure int) int {
	// homeground weight
	homeGround := 1.0
	if b.state.territory.Contains(pos) {
		homeGround = 1.1
	}
	// radial weight
	radial := math.Floor(1.0 + 10.0/(float64(b.pos.distance(pos))+0.01))

	return int(float64(pressure)/(homeGround*radial)) - 1
}

// queues an action to occupy a node by the given number of units
func (b *Bot) occupyNode(pos Position, units int) int {
	if b.available < units {
		units = b.available
	}

	if node := b.state.landIDs[pos]; units > 0 && node != "" {
		b.addAction(Action{
			Type:   OccupyLand,
			Target: node,
			Units:  units,
		})

		return units
	}

	return 0
}

// queues an action to remove all occupants from a node
func (b *Bot) leaveNode(pos Position) int {
	if node := b.state.landIDs[pos]; b.available > 0 && node != "" {
		b.addAction(Action{
			Type:   LeaveLand,
			Target: node,
			Units:  1,
		})

		return 1
	}

	return 0
}

func (b *Bot) getActions() []Action {
	// available gets updated as actions are queued
	b.available = b.state.availableUnits
	// engine can send a negative amount of available units
	if b.available < 0 {
		b.available = 0
	}

	// init data variables
	b.todo = make([]Action, 0)
	b.nodeAlloc = make(map[string]int)
	b.finalBudget = make(map[ResourceType]int)
	b.tier = b.env.config.tiers[b.state.tier]
	b.nextTier = b.env.config.tiers[b.state.tier+1]

	// track various state attributes
	b.trackers.rsc.addRow(b.state.rsc)
	b.trackers.actions.addRow(b.state.actionCount)
	b.trackers.rscActions.addRow(b.state.rscActionCount)
	b.trackers.edges.addRow(map[string]int{
		"INNER": b.state.innerEdges.Cardinality(),
		"OUTER": b.state.outerEdges.Cardinality(),
	})

	// PRIORITY 1: essential gathering
	b.essentialGathering(b.available)

	// PRIORITY 2: scouting
	b.scouting(b.available)

	// calculate how much non-regen resources are left on the map
	b.env.profiler.check("bot:remaining-rsc")
	remainRsc := b.calcRemainingRsc()

	b.trackers.remainRsc.addRow(remainRsc)

	// calculate the final resource spending budget
	// tier 6 is the maximum reachable tier with the current config
	targetTier := b.env.config.tiers[6]

	for rtype, rsc := range targetTier.rsc {
		// NOTE the factor of 2 acts as a margin of error
		bud := remainRsc[rtype] + b.state.rsc[rtype] - (2 * rsc.min)
		if bud < 0 {
			bud = 0
		}

		b.finalBudget[rtype] = bud
	}

	// PRIORITY 3: territory defence
	b.defence(b.capUnits(Defence, 0.2))

	// PRIORITY 4: expansion of territory
	b.expansion(b.available)

	// PRIORITY 5: extra resource gathering
	b.extraGathering(b.available)

	// PRIORITY 6: extra heat generation
	b.extraHeat(b.available)

	// track population
	b.trackers.population.addRow(map[string]int{
		"POPULATION":     b.state.population,
		"AVAILABLE":      b.state.availableUnits,
		"POST_AVAILABLE": b.available,
	})

	// track categories only after they've been updated with new unit counts
	b.trackers.categories.addRow(b.categories)

	return b.todo
}

func (b *Bot) essentialGathering(avail int) {
	b.env.profiler.check("bot:min-rsc")
	b.category = Essential

	if avail <= 0 {
		return
	}

	// ticks left for this round
	roundTicks := b.env.config.cycle - ((b.state.tick + 1) % b.env.config.cycle)
	// ticks left until the next tier will be reached
	tierTicks := (b.roundsUntilNextTier() * b.env.config.cycle) + roundTicks

	// calculates how much wood is needed to generate the specified amount of
	// heat
	woodRequired := func(heat int) int {
		return heat*b.env.config.campfire.wood/b.env.config.campfire.reward + 1
	}

	// calculate min resources needed to sustain consumption
	// number of rounds which should be sustainable
	const rscBuffer int = 2
	growth := b.tier.popChange.max

	// calculate minimum resources needed to sustain population
	minConsume := make(map[ResourceType]int)
	minConsume[Food] = b.rscRequired(rscBuffer, Food, growth)
	minConsume[Heat] = b.rscRequired(rscBuffer, Heat, growth)

	// heat compensation - boosts min wood requirement early-cycle so that wood
	// gathering is more stable
	heatComp := b.env.config.consumption[Heat] * float64(b.state.population)
	heatComp *= 1.0 + math.Pow(growth, float64(rscBuffer-1))
	heatComp *= float64(roundTicks) / float64(b.env.config.cycle)

	minConsume[Wood] = woodRequired(minConsume[Heat] + int(math.Ceil(heatComp)))

	// set the minimum resources to reach the next tier
	minTier := make(map[ResourceType]int)
	minTier[Stone] = b.nextTier.rsc[Stone].min
	minTier[Gold] = b.nextTier.rsc[Gold].min

	// put in some margin for error for the min tier calculations
	for k := range minTier {
		minTier[k] = int(float64(minTier[k]) * 1.5)
	}

	// merge minConsume and minTier for tracking
	minRsc := minConsume
	for k := range minTier {
		minRsc[k] = minTier[k]
	}

	b.trackers.minRsc.addRow(minRsc)
	b.trackers.pendingRsc.addRow(b.state.pendingRsc)

	// calculate min units needed to reach min targets
	minUnits := b.unitsRequired(minConsume, roundTicks)
	for k, v := range b.unitsRequired(minTier, tierTicks) {
		minUnits[k] = v
	}

	// limit campers by available wood
	if max := b.state.rsc[Wood] / b.env.config.campfire.wood; max < minUnits[Heat] {
		minUnits[Heat] = max
	}

	// distribute the minimum amount of units required to sustain the population
	for rsc, needed := range minUnits {
		b.gatherResource(rsc, needed)
	}
}

func (b *Bot) scouting(avail int) {
	b.env.profiler.check("bot:scouting")

	done := make([]string, 0)
	for avail > 0 {
		if tower, ok := b.nextTower(done); ok {
			b.addAction(Action{
				Type:   Scout,
				Target: tower,
				Units:  1,
			})

			done = append(done, tower)
			avail -= 1
		} else {
			break
		}
	}
}

// TODO allow expansion into claimed territory?
func (b *Bot) expansion(avail int) {
	b.env.profiler.check("bot:expansion")
	b.category = Expansion

	if avail <= 0 {
		return
	}

	// calculate the pending attributes due to builders already sent out
	pending := struct {
		territory mapset.Set[Position]
		cost      map[ResourceType]int
		count     map[BuildingType]int
	}{}

	pending.territory = mapset.NewSet[Position]()
	pending.cost = make(map[ResourceType]int)
	pending.count = make(map[BuildingType]int)

	for _, action := range b.state.pending {
		// check if it's a building action
		switch action.atype {
		case BuildQuarry:
		case BuildFarmersGuild:
		case BuildLumberMill:
		case BuildOutpost:
		case BuildRoad:

		default:
			continue
		}

		build := BuildingType(action.atype)
		node := action.target

		// update the pending territory
		pending.territory = pending.territory.Union(
			b.buildSquare(build, b.state.availableNodes[node]),
		)

		// calculate a new true cost and update the pending cost
		for rsc, c := range b.env.config.buildings[build].baseCost {
			// calculate the true cost
			c += (b.state.bldCount[build] + pending.count[build]) * c / 2
			pending.cost[rsc] += c
		}

		// update the pending count
		pending.count[build]++
	}

	// calculate building budget
	budget := make(map[ResourceType]int)

	for _, r := range RESOURCES {
		// first limit by the tier resource constrains/consumption req
		budget[r] = b.state.rsc[r] - b.nextTier.rsc[r].min
		// remove pending cost
		budget[r] -= pending.cost[r]
		// then by the final budget
		if b.finalBudget[r] < budget[r] {
			budget[r] = b.finalBudget[r]
		}
	}

	// building options to consider
	options := []BuildingType{
		Quarry,
		FarmersGuild,
		LumberMill,
		Outpost,
	}

	// calculate the true cost for each building type
	cost := make(map[BuildingType]map[ResourceType]int)
	for _, build := range options {
		cost[build] = make(map[ResourceType]int)
		for rsc, c := range b.env.config.buildings[build].baseCost {
			// calculate the true cost (including pending buildings)
			c += (b.state.bldCount[build] + pending.count[build]) * c / 2
			cost[build][rsc] = c
		}
	}

	// sort the building options by their cost
	sort.Slice(options, func(i, j int) bool {
		b1, b2 := options[i], options[j]
		for r := range cost[b1] {
			if cost[b1][r] > cost[b2][r] {
				return false
			}
		}

		return true
	})

	// check if the cheapest building fits within our budget
	build := options[0]
	fits := true

	for r, c := range cost[build] {
		if budget[r] < c {
			fits = false
			break
		}
	}

	if fits {
		// building that fits within the budget selected, select the node
		// to build on
		node := ""
		woodClaims := 0
		nodeClaims := 0

		// calculate the unclaimed territory (taking into account the pending
		// territory)
		unclaimed := b.state.unclaimed.Difference(pending.territory)
		unclaimedWood := b.state.rscPositions[Wood].Intersect(unclaimed)

		// ignore nodes pending/already built on or nodes sittting on the edge
		// of the bot's territory (might be overtaken, leading to a failed
		// build)
		ignored := b.state.buildPos.Union(b.state.pendingBuildPos).Union(b.state.innerEdges)

		for n, p := range b.state.availableNodes {
			// check if the position should be ignored and that the position is
			// definitely inside the bot's territory (looks like engine is
			// sending wrong available nodes)
			if ignored.Contains(p) || !b.state.territory.Contains(p) {
				continue
			}

			// calculate positions around the building at this node
			square := b.buildSquare(build, p)

			// calculate the wood claims
			w := square.Intersect(unclaimedWood).Cardinality()
			if w >= woodClaims {
				// calculate the territory claims
				t := square.Intersect(unclaimed).Cardinality()

				if w > woodClaims || (w == woodClaims && t >= nodeClaims) {
					woodClaims = w
					nodeClaims = t
					node = n
				}
			}
		}

		// check if there is anything left to claim, if there is send a
		// unit to build
		if woodClaims > 0 || nodeClaims > 0 {
			b.addAction(Action{
				Type:   ActionType(build),
				Target: node,
				Units:  1,
			})
		}
	}
}

func (b *Bot) extraHeat(avail int) {
	b.category = ExtraHeat
	b.env.profiler.check("bot:extra-heat")

	if avail <= 0 {
		return
	}

	// amount of rounds left in this game
	gameRounds := (b.env.config.maxTicks - b.state.tick) / b.env.config.cycle

	// calculate the maximum heat that would be needed to grow until the end of
	// the game
	maxHeat := b.rscRequired(gameRounds+2, Heat, b.tier.popChange.max)

	// check if we reached the maximum heat, if so just gather as much wood as
	// possible
	if b.state.rsc[Heat] > maxHeat {
		if len(b.state.rscOrdering[Wood]) == 0 {
			// no wood left, just return
			return
		}

		node := b.state.rscOrdering[Wood][0]
		max := (b.tier.rsc[Wood].max - b.state.rsc[Wood]) / b.state.resources[node].reward
		max -= b.state.rscActionCount[Wood]

		if max < avail {
			avail = max
		}

		b.gatherResource(Wood, avail)
		return
	}

	// calculate the hysteresis point for the wood threshold
	const upper = 0.8
	const lower = 0.7

	var thresh float64
	if b.burning {
		thresh = lower
	} else {
		thresh = upper
	}

	// consider pending wood as well to smoothen out collection
	botWood := b.state.rsc[Wood] + int(b.state.pendingRsc[Wood])

	// check if the bot has enough wood to be burning
	if botWood < int(float64(b.tier.rsc[Wood].max)*thresh) {
		// not enough wood to be burning, just send all units to gather wood
		log.Tracef("t%v: only gathering wood", b.state.tick)
		b.burning = false

		b.gatherResource(Wood, avail)
	} else {
		//enough wood, burn 'em like there's no tomorrow
		log.Tracef("t%v: balancing wood gathering/burning", b.state.tick)
		b.burning = true

		// wood reward/consumption per unit per tick

		// calculate average wood reward based on pending actions
		nodes := mapset.NewSet[string]()
		for _, action := range b.state.pending {
			if action.atype == Lumber {
				nodes.Add(action.target)
			}
		}

		var reward float64
		if count := nodes.Cardinality(); count > 0 {
			// TODO calculate count from resources that are not nil
			for _, node := range nodes.ToSlice() {
				if rn := b.state.resources[node]; rn != nil {
					reward += rn.rewardPerTick
				}
			}

			reward /= float64(count)
		} else {
			reward = b.avgReward(Wood)
		}

		consume := float64(b.env.config.campfire.wood) / float64(b.env.config.campfire.workTime+1)
		sum := reward + consume

		// current + possible allocated units
		camp := b.state.rscActionCount[Heat]
		lumb := b.state.rscActionCount[Wood]
		total := camp + lumb + avail

		// ideal setpoints
		setCamp := int(reward / sum * float64(total))
		setLumb := int(consume / sum * float64(total))

		// make sure we're not burning too much wood
		availableWood := b.state.rsc[Wood]
		if b.finalBudget[Wood] < availableWood {
			availableWood = b.finalBudget[Wood]
		}

		// send out camping units
		if setCamp > camp {
			units := setCamp - camp

			// limit by available wood
			maxUnits := availableWood / b.env.config.campfire.wood
			maxUnits -= b.state.rscActionCount[Heat]

			if maxUnits < units {
				units = maxUnits
			}

			// limit by available units
			if avail < units {
				units = avail
			}

			if units > 0 {
				b.gatherResource(Heat, units)
				avail -= units
			}
		}

		// send out lumbering units
		if setLumb > lumb {
			units := setLumb - lumb

			// limit by available units
			if avail < units {
				units = avail
			}

			b.gatherResource(Wood, units)
		}
	}
}

func (b *Bot) extraGathering(avail int) {
	b.category = ExtraGathering
	b.env.profiler.check("bot:extra-gathering")

	if avail <= 0 {
		return
	}

	// resources to try and gather, ordered by importance
	gather := []ResourceType{
		Gold,
		Stone,
		Food,
	}

	// calculate the max units that can be distributed for each resource
	max := make(map[ResourceType]int)
	for _, r := range gather {
		// if no nodes of this resource are available cap the units to zero
		if len(b.state.rscOrdering[r]) == 0 {
			max[r] = 0
			continue
		}

		node := b.state.rscOrdering[r][0]
		max[r] = (b.tier.rsc[r].max - b.state.rsc[r]) / b.state.resources[node].reward
		max[r] -= b.state.rscActionCount[r]
	}

	// first attempt to fairly distribute units
	fair := avail / len(gather)
	for _, r := range gather {
		u := fair

		// cap by the max units
		if u > max[r] {
			u = max[r]
		}

		// allocate
		if u > 0 {
			b.gatherResource(r, u)
			avail -= u
			max[r] -= u
		}
	}

	// next greedily allocate units to take up any unallocated units
	for _, r := range gather {
		u := avail

		// cap by the max units
		if u > max[r] {
			u = max[r]
		}

		// allocate
		if u > 0 {
			b.gatherResource(r, u)
			avail -= u
		}
	}
}

func (b *Bot) maxPressure(pos Position) (string, int) {
	id := ""
	max := -1

	for bot, occ := range b.state.occupancy[pos] {
		if occ.pressure > max {
			id = bot
			max = occ.pressure
		}
	}

	return id, max
}

func (b *Bot) defence(avail int) {
	b.category = Defence
	b.env.profiler.check("bot:defence")

	if avail <= 0 {
		return
	}

	// calculate current presence at all edges
	current := make(map[Position]int, b.env.config.mapSize*b.env.config.mapSize)

	for pos, occ := range b.state.occupancy {
		current[pos] = occ[b.id].units
	}

	// leave nodes where occupation is no longer neccessary

	// NOTE not abandoning surrounded nodes, computation would be too expensive
	// and they're likely to just fall to enemy hands anyway
	unitZone := b.state.outerEdges.Union(b.state.territory)
	safeZone := b.state.territory.Difference(b.state.innerEdges)
	for pos := range current {
		if current[pos] <= 0 || b.state.pendingLeavers.Contains(b.state.landIDs[pos]) {
			continue
		}

		switch {
		case !unitZone.Contains(pos):
			// leave nodes deep in enemy territory, better use the units to
			// defend home
			log.Tracef("abandoning deep enemy territory %v", pos)
			avail -= b.leaveNode(pos)
		case len(b.state.occupancy[pos]) == 1 && safeZone.Contains(pos):
			// leave nodes inside our territory where we are the only occupant
			log.Tracef("leaving home territory %v", pos)
			avail -= b.leaveNode(pos)
		}

		if avail <= 0 {
			break
		}
	}

	distribute := func(_edges *mapset.Set[Position], action string) {
		edges := (*_edges).ToSlice()

		hasWood := make(map[Position]int, len(edges))
		maxID := make(map[Position]string, len(edges))
		units := make(map[Position]int, len(edges))

		// calculate sorting paramaters
		for _, pos := range edges {
			// calculate the max pressure and corresponding bot id for the pos
			var pressure int
			maxID[pos], pressure = b.maxPressure(pos)

			// calculate the needed units to attack/defend the node
			u := int(math.Ceil(float64(b.pressureUnits(pos, pressure)) * 1.5))
			if u <= 0 {
				u = 1
			}

			u -= b.state.pendingOccupants[b.state.landIDs[pos]]
			u -= current[pos]

			units[pos] = u

			// check if this node is sitting on top of a wood node
			if b.state.rscPositions[Wood].Contains(pos) {
				hasWood[pos] = 1
			} else {
				hasWood[pos] = 0
			}
		}

		// sort according the node priority/units needed to defend it
		sort.Slice(edges, func(i, j int) bool {
			ip, jp := edges[i], edges[j]
			if hasWood[ip] == hasWood[jp] {
				return units[ip] < units[jp]
			}

			// using gt because nodes with wood are prioritized
			return hasWood[ip] > hasWood[jp]
		})

		// distribute units, starting with most important/least units
		for _, pos := range edges {
			id, u := maxID[pos], units[pos]

			// check if this bot already dominates the node and that we have an
			// occupancy
			if id == b.id && current[pos] > 0 {
				continue
			}

			// distribute the units
			if u > 0 && u <= avail {
				log.Tracef("mounting %v on %v", action, pos)
				avail -= b.occupyNode(pos, u)
			}

			if avail <= 0 {
				break
			}
		}
	}

	// defend inner edges
	// NOTE will also establish presence on inner edges due to 1-unit minimum
	distribute(&b.state.innerEdges, "defence")

	if avail <= 0 {
		return
	}

	// attack outer edges
	distribute(&b.state.outerEdges, "attack")
}
