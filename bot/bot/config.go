package main

import (
	"encoding/json"

	"github.com/tidwall/gjson"
)

type Range[T any] struct {
	min T
	max T
}

type PopulationTier struct {
	name      string
	maxPop    int
	popChange Range[float64]
	rsc       map[ResourceType]Range[int]
}

type BuildingConfig struct {
	bonus     int
	territory int
	score     float64
	buildTime int
	baseCost  map[ResourceType]int
}

type Config struct {
	tiers       []PopulationTier
	cycle       int
	maxTicks    int
	surplus     map[ResourceType]float64
	consumption map[ResourceType]float64
	scoutTime   int
	campfire    struct {
		wood     int
		reward   int
		workTime int
	}
	buildings   map[BuildingType]BuildingConfig
	regionSize  int
	regionCount int
	mapSize     int
}

// parses raw game config into relevant data structures
func parseConfig(c *Config, rawMessage json.RawMessage) {
	// parse the raw message as json
	raw := gjson.ParseBytes(rawMessage)

	// cycle length and game max ticks
	c.cycle = int(raw.Get("processTick").Int())
	c.maxTicks = int(raw.Get("maxTicks").Int())

	// population tiers
	c.tiers = make([]PopulationTier, 0)

	for _, tier := range raw.Get("populationTiers").Array() {
		popChange := tier.Get("populationChangeFactorRange").Array()

		rsc := make(map[ResourceType]Range[int])
		mins := tier.Get("tierResourceConstraints").Map()
		maxs := tier.Get("tierMaxResources").Map()

		for key := range mins {
			rsc[strToResource[key]] = Range[int]{
				min: int(mins[key].Int()),
				max: int(maxs[key].Int()),
			}
		}

		c.tiers = append(c.tiers, PopulationTier{
			name:   tier.Get("name").String(),
			maxPop: int(tier.Get("maxPopulation").Int()),
			popChange: Range[float64]{
				min: popChange[0].Float(),
				max: popChange[1].Float(),
			},
			rsc: rsc,
		})
	}

	// surplus resource importance
	c.surplus = make(map[ResourceType]float64)
	for rsc, surplus := range raw.Get("resourceImportance").Map() {
		c.surplus[strToResource[rsc]] = surplus.Float()
	}

	// consumption ratio
	c.consumption = make(map[ResourceType]float64)
	for rsc, consumption := range raw.Get("unitConsumptionRatio").Map() {
		c.consumption[strToResource[rsc]] = consumption.Float()
	}

	// scout working time
	c.scoutTime = int(raw.Get("scoutWorkTime").Int())

	// campfire settings
	campfire := raw.Get("resourceGenerationConfig.campfire")
	c.campfire.wood = int(campfire.Get("resourceConsumption.Wood.0").Int())
	c.campfire.reward = int(campfire.Get("rewardRange.0").Int())
	// NOTE engine doesn't actually use campfire worktime, it uses a hardcoded zero
	// c.campfire.workTime = int(campfire.Get("workTimeRange.0").Int())
	c.campfire.workTime = 0

	// building configs
	c.buildings = make(map[BuildingType]BuildingConfig)
	for _, building := range raw.Get("buildings").Array() {
		b := BuildingType(building.Get("buildingType").Int())

		cost := make(map[ResourceType]int)
		for rsc, val := range building.Get("cost").Map() {
			cost[strToResource[rsc]] = int(val.Int())
		}

		c.buildings[b] = BuildingConfig{
			bonus:     int(building.Get("statusEffectMultiplier").Int()),
			territory: int(building.Get("territorySquare").Int()),
			score:     building.Get("scoreMultiplier").Float(),
			buildTime: int(building.Get("buildTime").Int()),
			baseCost:  cost,
		}
	}

	// map size
	c.regionSize = int(raw.Get("regionSize").Int())
	c.regionCount = int(raw.Get("numberOfRegionsInMapLength").Int())
	c.mapSize = c.regionSize * c.regionCount

	// calculate all positions
	for x := 0; x < c.mapSize; x++ {
		for y := 0; y < c.mapSize; y++ {
			allPositions.Add(Position{
				x: x,
				y: y,
			})
		}
	}
}
