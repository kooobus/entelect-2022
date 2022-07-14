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
	bonus     float64
	territory int
	score     float64
	buildTime int
	baseCost  map[ResourceType]int
}

type Config struct {
	tiers          []PopulationTier
	cycle          int
	maxTicks       int
	surplus        map[ResourceType]float64
	consumption    map[ResourceType]float64
	scoutTime      int
	campfireWood   int
	campfireReward int
	buildings      map[BuildingType]BuildingConfig
	regionSize     int
	regionCount    int
	mapSize        int
}

// parses raw game config into relevant data structures
func (c *Config) parse(rawMessage json.RawMessage) {
	// parse the raw message as json
	rawConfig := gjson.ParseBytes(rawMessage)

	// maps strings to resource types
	strToRsc := map[string]ResourceType{
		"wood":  Wood,
		"food":  Food,
		"stone": Stone,
		"gold":  Gold,
		"heat":  Heat,
	}

	// cycle length and game max ticks
	c.cycle = int(rawConfig.Get("processTick").Int())
	c.maxTicks = int(rawConfig.Get("maxTicks").Int())

	// population tiers
	c.tiers = make([]PopulationTier, 0)

	for _, tier := range rawConfig.Get("populationTiers").Array() {
		popChange := tier.Get("populationChangeFactorRange").Array()

		rsc := make(map[ResourceType]Range[int])
		mins := tier.Get("tierResourceConstraints").Map()
		maxs := tier.Get("tierMaxResources").Map()

		for key, _ := range mins {
			rsc[strToRsc[key]] = Range[int]{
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
	for rsc, surplus := range rawConfig.Get("resourceImportance").Map() {
		c.surplus[strToRsc[rsc]] = surplus.Float()
	}

	// consumption ratio
	c.consumption = make(map[ResourceType]float64)
	for rsc, consumption := range rawConfig.Get("unitConsumptionRatio").Map() {
		c.consumption[strToRsc[rsc]] = consumption.Float()
	}

	// scout working time
	c.scoutTime = int(rawConfig.Get("scoutWorkTime").Int())

	// campfire settings
	campfire := rawConfig.Get("resourceGenerationConfig.campfire")
	c.campfireWood = int(campfire.Get("resourceConsumption.Wood.0").Int())
	c.campfireReward = int(campfire.Get("rewardRange.0").Int())

	// building configs
	c.buildings = make(map[BuildingType]BuildingConfig)
	for _, building := range rawConfig.Get("buildings").Array() {
		b := BuildingType(building.Get("buildingType").Int())

		cost := make(map[ResourceType]int)
		for rsc, val := range building.Get("cost").Map() {
			cost[strToRsc[rsc]] = int(val.Int())
		}

		c.buildings[b] = BuildingConfig{
			bonus:     building.Get("statusEffectMultiplier").Float(),
			territory: int(building.Get("territorySquare").Int()),
			score:     building.Get("scoreMultiplier").Float(),
			buildTime: int(building.Get("buildTime").Int()),
			baseCost:  cost,
		}
	}

	// map size
	c.regionSize = int(rawConfig.Get("regionSize").Int())
	c.regionCount = int(rawConfig.Get("numberOfRegionsInMapLength").Int())
	c.mapSize = c.regionSize * c.regionCount
}
