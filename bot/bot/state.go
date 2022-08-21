package main

import (
	"hash/maphash"
	"math"
	"sort"

	mapset "github.com/deckarep/golang-set/v2"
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

type Occupancy struct {
	pressure int
	units    int
}

type ScoutTower struct {
	pos     Position
	scouted bool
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

// hash for territory edge calculations
var terrHasher maphash.Hash
var edgeCache = make(map[uint64]*mapset.Set[Position])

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
	scoutTowers map[string]*ScoutTower
	// resource nodes
	resources map[string]*ResourceNode
	// resource positions for territory calculations
	rscPositions map[ResourceType]mapset.Set[Position]
	// resources ordered by their reward per ticks
	rscOrdering map[ResourceType][]string
	// available nodes
	availableNodes map[string]Position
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
	// positions on which buildings have been placed
	buildPos mapset.Set[Position]
	// positions to which there is currently a unit on their way to place a
	// building
	pendingBuildPos mapset.Set[Position]
	// count of each building type
	bldCount map[BuildingType]int
	// pending actions
	pending []PendingAction
	// pending resources gathered
	pendingRsc map[ResourceType]float64
	// claimed territory (this bot)
	territory mapset.Set[Position]
	// claimed territory (other bots)
	otherTerritory mapset.Set[Position]
	// inner edges (territory of this bot bordering on other bots' territory)
	innerEdges mapset.Set[Position]
	// outer edges (territory of other bots bordering on this bot's territory)
	outerEdges mapset.Set[Position]
	// maps positions -> bots -> occupancy
	occupancy map[Position]map[string]Occupancy
	// units on their way to occupy land
	pendingOccupants map[string]int
	// units on their way to remove all occupants from land
	pendingLeavers mapset.Set[string]
	// maps land node positions to their ids
	landIDs map[Position]string
	// maps land node ids to their positions
	landPositions map[string]Position
	// count of each action type being performed
	actionCount map[ActionType]int
	// count of each resource type being retrieved
	rscActionCount map[ResourceType]int
	// count of the number of units currently occupying land
	occupierCount int
}

// calculates the edges of outer territory bordering on inner territory and
// stores it in dest
// TODO be on the lookout for collision errors
func calcEdges(inner, outer, dest *mapset.Set[Position]) {
	// sort the inner territory so that we can calculate a stable hash
	territory := (*inner).ToSlice()
	sort.Slice(territory, func(i, j int) bool {
		p1, p2 := territory[i], territory[j]
		if p1.x == p2.x {
			return p1.y < p2.y
		}

		return p1.x < p2.x
	})

	// calculate the inner territory hash
	terrHasher.Reset()
	for _, pos := range territory {
		terrHasher.Write([]byte{byte(pos.x), byte(pos.y)}) //nolint:errcheck
	}

	hash := terrHasher.Sum64()

	// check if the edges has already been calculated and cached
	var edges mapset.Set[Position]
	if e, ok := edgeCache[hash]; ok {
		edges = *e
	} else {
		// calculate all the territory edges
		edges = mapset.NewSet[Position]()
		for _, pos := range territory {
			for x := pos.x - 1; x <= pos.x+1; x++ {
				for y := pos.y - 1; y <= pos.y+1; y++ {
					edges.Add(Position{
						x: x,
						y: y,
					})
				}
			}
		}

		edgeCache[hash] = &edges
	}

	// calculate the edge intersection
	*dest = edges.Intersect(*outer)
}

func parseState(env *Environment, rawState map[string]interface{}) State {
	type umap = map[string]interface{}
	type uarray = []interface{}

	s := State{}
	world := rawState["world"].(umap)
	wmap := world["map"].(umap)

	// meta info about the world
	env.profiler.check("state:meta")
	s.tick = int(world["currentTick"].(float64))

	// scout towers
	env.profiler.check("state:towers")
	towers := wmap["scoutTowers"].(uarray)

	s.scoutTowers = make(map[string]*ScoutTower, len(towers))
	scoutRegions := make(map[Position]string)
	for _, tower := range towers {
		t := tower.(umap)
		p := t["position"].(umap)

		id := t["id"].(string)
		pos := Position{
			x: int(p["x"].(float64)),
			y: int(p["y"].(float64)),
		}

		s.scoutTowers[id] = &ScoutTower{
			pos: pos,
		}

		// mark this tower as the region's tower
		region := Position{
			x: pos.x - (pos.x % env.config.regionSize),
			y: pos.y - (pos.y % env.config.regionSize),
		}

		scoutRegions[region] = id
	}

	// resource nodes
	env.profiler.check("state:resources")
	resources := wmap["nodes"].(uarray)

	s.resources = make(map[string]*ResourceNode, len(resources))
	s.rscPositions = make(map[ResourceType]mapset.Set[Position])

	for _, rsc := range []ResourceType{Wood} {
		s.rscPositions[rsc] = mapset.NewSet[Position]()
	}

	for _, rawRsc := range resources {
		rsc := rawRsc.(umap)
		rtype := ResourceType(rsc["type"].(float64))

		// node might not have regen rate and nil value is not an int so do
		// safe type assert
		regen, _ := rsc["regenerationRate"].(float64)
		pos := Position{
			x: int(rsc["position"].(umap)["x"].(float64)),
			y: int(rsc["position"].(umap)["y"].(float64)),
		}

		node := &ResourceNode{
			rtype:        rtype,
			pos:          pos,
			amount:       int(rsc["amount"].(float64)),
			maxUnits:     int(rsc["maxUnits"].(float64)),
			currentUnits: int(rsc["currentUnits"].(float64)),
			reward:       int(rsc["reward"].(float64)),
			workTime:     int(rsc["workTime"].(float64)),
			regenRate:    int(regen),
		}

		s.resources[rsc["id"].(string)] = node

		// if tracking this resource type's positions, add it
		if val, ok := s.rscPositions[rtype]; ok {
			val.Add(node.pos)
		}

		// mark the tower in this node's region as scouted
		region := Position{
			x: pos.x - (pos.x % env.config.regionSize),
			y: pos.y - (pos.y % env.config.regionSize),
		}

		s.scoutTowers[scoutRegions[region]].scouted = true
	}

	// available nodes
	env.profiler.check("state:available")
	availableNodes := wmap["availableNodes"].(uarray)
	s.availableNodes = make(map[string]Position, len(availableNodes))

	for _, n := range availableNodes {
		node := n.(umap)
		pos := node["position"].(umap)
		s.availableNodes[node["id"].(string)] = Position{
			x: int(pos["x"].(float64)),
			y: int(pos["y"].(float64)),
		}
	}

	// iterate through all the bot states and parse the relevant bits
	env.profiler.check("state:bot")
	s.claimed = mapset.NewSet[Position]()
	s.otherTerritory = mapset.NewSet[Position]()
	s.occupancy = make(
		map[Position]map[string]Occupancy,
		env.config.mapSize*env.config.mapSize,
	)
	s.landIDs = make(
		map[Position]string,
		env.config.mapSize*env.config.mapSize,
	)
	s.landPositions = make(
		map[string]Position,
		env.config.mapSize*env.config.mapSize,
	)
	occupierCount := make(map[string]int)
	s.buildPos = mapset.NewSet[Position]()

	for _, _rawBot := range rawState["bots"].(uarray) {
		rawBot := _rawBot.(umap)

		// convert bot's territory to set and update the list of occupancies
		territory := mapset.NewSet[Position]()

		for _, _t := range rawBot["territory"].(uarray) {
			t := _t.(umap)

			pos := Position{
				x: int(t["x"].(float64)),
				y: int(t["y"].(float64)),
			}

			// store the occupancy for each occupant of this territory node
			s.occupancy[pos] = make(map[string]Occupancy)
			for _, _occ := range t["occupants"].(uarray) {
				occ := _occ.(umap)

				id := occ["botId"].(string)
				units := int(occ["count"].(float64))

				s.occupancy[pos][id] = Occupancy{
					units:    units,
					pressure: int(occ["pressure"].(float64)),
				}

				occupierCount[id] += units
			}

			// add the position to the bot's territory
			territory.Add(pos)
			// map the position to its id
			id := t["nodeOnLand"].(string)
			s.landIDs[pos] = id
			s.landPositions[id] = pos
		}

		// check if this is another bot, if so skip the rest of this block
		if rawBot["id"].(string) != env.bot.id {
			s.otherTerritory = s.otherTerritory.Union(territory)
			continue
		}

		// check if the bot's position has been set yet
		if env.bot.pos == (Position{}) {
			pos := rawBot["baseLocation"].(umap)
			env.bot.pos = Position{
				x: int(pos["x"].(float64)),
				y: int(pos["y"].(float64)),
			}
		}

		// parse various basic attrs of bot's state
		s.tier = int(rawBot["currentTierLevel"].(float64))
		s.population = int(rawBot["population"].(float64))
		s.availableUnits = int(rawBot["availableUnits"].(float64))
		s.territory = territory

		// available resources
		s.rsc = make(map[ResourceType]int)
		for _, r := range []string{"wood", "food", "stone", "gold", "heat"} {
			s.rsc[strToResource[r]] = int(rawBot[r].(float64))
		}

		// count each type of building and store their positions
		s.bldCount = make(map[BuildingType]int)
		for _, b := range rawBot["buildings"].(uarray) {
			build := b.(umap)
			s.bldCount[BuildingType(build["type"].(float64))]++

			s.buildPos.Add(Position{
				x: int(build["position"].(umap)["x"].(float64)),
				y: int(build["position"].(umap)["y"].(float64)),
			})
		}

		// parse the currently pending actions
		pending := rawBot["actions"].(uarray)
		s.pending = make([]PendingAction, len(pending))
		s.actionCount = make(map[ActionType]int)
		s.rscActionCount = make(map[ResourceType]int)

		for i, _rawAction := range pending {
			rawAction := _rawAction.(umap)

			action := PendingAction{
				atype:     ActionType(rawAction["actionType"].(float64)),
				target:    rawAction["targetNodeId"].(string),
				startTick: int(rawAction["tickReceived"].(float64)),
				units:     int(rawAction["numberOfUnits"].(float64)),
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

	// calculate the occupier count
	s.occupierCount = occupierCount[env.bot.id]

	// calculate the pending occupants and building positions
	s.pendingOccupants = make(map[string]int)
	s.pendingLeavers = mapset.NewSet[string]()
	s.pendingBuildPos = mapset.NewSet[Position]()
	for _, action := range s.pending {
		switch action.atype {
		case OccupyLand:
			s.pendingOccupants[action.target] += action.units
		case LeaveLand:
			s.pendingLeavers.Add(action.target)
		case BuildQuarry, BuildFarmersGuild, BuildLumberMill, BuildOutpost, BuildRoad:
			if pos, ok := s.availableNodes[action.target]; ok {
				s.pendingBuildPos.Add(pos)
			}
		}
	}

	// calculate the total claimed territory
	s.claimed = s.otherTerritory.Union(s.territory)

	// calculate inner edges (edges of this bot's territory bordering on other
	// bot's territory)
	env.profiler.check("state:bot:inner-edges")
	calcEdges(&s.otherTerritory, &s.territory, &s.innerEdges)

	// calculate outer edges (edges of other bots' territory bordering on ours)
	env.profiler.check("state:bot:outer-edges")
	calcEdges(&s.territory, &s.otherTerritory, &s.outerEdges)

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
			// check resource is in this bot's territory, or if not, if it's in
			// another bot's territory
			if s.territory.Contains(rsc.pos) {
				// increase the reward by the buff building bonus
				rsc.reward += s.bldCount[bld] * env.config.buildings[bld].bonus
			} else if s.claimed.Contains(rsc.pos) {
				// decrease the reward by the debuff penalty
				rsc.reward = int(math.RoundToEven(float64(rsc.reward) * 0.7))
			}
		}

		// update the node's calculated parameters
		rsc.calcParameters(env)
	}

	// sort each resource type by their reward per tick values
	env.profiler.check("state:resources:order")
	rscNodeTypes := []ResourceType{Food, Wood, Stone, Gold}

	// sort the resources into their different types
	s.rscOrdering = make(map[ResourceType][]string)
	for _, rsc := range rscNodeTypes {
		s.rscOrdering[rsc] = make([]string, 0, len(s.resources))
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
	cfWork := float64(env.config.campfire.workTime + 1)
	cfReward := float64(env.config.campfire.reward) / cfWork
	cfCost := float64(env.config.campfire.wood) / cfWork

	for _, a := range s.pending {
		ticks := s.tick - a.startTick
		effective := float64(ticks * a.units)

		if a.atype == StartCampfire {
			s.pendingRsc[Heat] += effective * cfReward
			s.pendingRsc[Wood] -= effective * cfCost
		} else if rsc, ok := s.resources[a.target]; ok {
			s.pendingRsc[rsc.rtype] += effective * rsc.rewardPerTick
		}
	}

	// calculate all the unclaimed positions
	env.profiler.check("state:unclaimed")
	s.unclaimed = allPositions.Difference(s.claimed)

	// remove scout towers from unclaimed as they're not claimable
	for _, tower := range s.scoutTowers {
		s.unclaimed.Remove(tower.pos)
	}

	return s
}
