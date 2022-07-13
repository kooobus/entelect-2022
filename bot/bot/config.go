package main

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

type Config struct {
	tiers          []PopulationTier
	cycle          int
	maxTicks       int
	surplus        map[ResourceType]float64
	consumption    map[ResourceType]float64
	scoutTime      int
	campfireWood   int
	campfireReward int
}

// parses raw game config into relevant data structures
func (c *Config) parse(rawConfig map[string]interface{}) {
	// maps strings to resource types
	strToRsc := map[string]ResourceType{
		"wood":  Wood,
		"food":  Food,
		"stone": Stone,
		"gold":  Gold,
		"heat":  Heat,
	}

	// population tiers
	c.tiers = make([]PopulationTier, 0)
	for _, rawTier := range rawConfig["populationTiers"].([]interface{}) {
		tier := rawTier.(map[string]interface{})
		popChange := tier["populationChangeFactorRange"].([]interface{})

		rsc := make(map[ResourceType]Range[int])
		mins := tier["tierResourceConstraints"].(map[string]interface{})
		maxs := tier["tierMaxResources"].(map[string]interface{})

		for r, _ := range mins {
			rsc[strToRsc[r]] = Range[int]{
				min: int(mins[r].(float64)),
				max: int(maxs[r].(float64)),
			}
		}

		c.tiers = append(c.tiers, PopulationTier{
			name:   tier["name"].(string),
			maxPop: int(tier["maxPopulation"].(float64)),
			popChange: Range[float64]{
				min: popChange[0].(float64),
				max: popChange[1].(float64),
			},
			rsc: rsc,
		})
	}

	// cycle length and game max ticks
	c.cycle = int(rawConfig["processTick"].(float64))
	c.maxTicks = int(rawConfig["maxTicks"].(float64))

	// surplus resource importance
	c.surplus = make(map[ResourceType]float64)
	for rsc, surplus := range rawConfig["resourceImportance"].(map[string]interface{}) {
		c.surplus[strToRsc[rsc]] = surplus.(float64)
	}

	// consumption ratio
	c.consumption = make(map[ResourceType]float64)
	for rsc, consumption := range rawConfig["unitConsumptionRatio"].(map[string]interface{}) {
		c.consumption[strToRsc[rsc]] = consumption.(float64)
	}

	// scout working time
	c.scoutTime = int(rawConfig["scoutWorkTime"].(float64))

	// campfire settings
	campfire := rawConfig["resourceGenerationConfig"].(map[string]interface{})["campfire"]

	c.campfireWood = int(campfire.(map[string]interface{})["resourceConsumption"].(map[string]interface{})["Wood"].([]interface{})[0].(float64))
	c.campfireReward = int(campfire.(map[string]interface{})["rewardRange"].([]interface{})[0].(float64))

	// TODO buildings
	// TODO region size
}
