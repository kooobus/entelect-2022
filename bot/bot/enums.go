package main

type ActionType int

const (
	Scout             ActionType = 1
	Mine              ActionType = 2
	Farm              ActionType = 3
	Lumber            ActionType = 4
	StartCampfire     ActionType = 5
	BuildQuarry       ActionType = 6
	BuildFarmersGuild ActionType = 7
	BuildLumberMill   ActionType = 8
	BuildOutpost      ActionType = 9
	BuildRoad         ActionType = 10
	OccupyLand        ActionType = 11
	LeaveLand         ActionType = 12
)

var ACTIONS = []ActionType{
	Scout,
	Mine,
	Farm,
	Lumber,
	StartCampfire,
	BuildQuarry,
	BuildFarmersGuild,
	BuildLumberMill,
	BuildOutpost,
	BuildRoad,
	OccupyLand,
	LeaveLand,
}

var ACTIONS_STR = []string{
	"SCOUT",
	"MINE",
	"FARM",
	"LUMBER",
	"CAMPFIRE",
	"QUARRY",
	"FARMERS_GUILD",
	"LUMBER_MILL",
	"OUTPOST",
	"ROAD",
	"OCCUPY_LAND",
	"LEAVE_LAND",
}

func (a ActionType) String() string {
	return ACTIONS_STR[int(a)-1]
}

type ResourceType int

const (
	Wood  ResourceType = 1
	Food  ResourceType = 2
	Stone ResourceType = 3
	Gold  ResourceType = 4
	Heat  ResourceType = 5
)

var RESOURCES = []ResourceType{
	Wood,
	Food,
	Stone,
	Gold,
	Heat,
}

var RESOURCES_STR = []string{
	"WOOD",
	"FOOD",
	"STONE",
	"GOLD",
	"HEAT",
}

func (r ResourceType) String() string {
	return RESOURCES_STR[int(r)-1]
}

type BuildingType int

const (
	Base         BuildingType = 1
	Quarry       BuildingType = 6
	FarmersGuild BuildingType = 7
	LumberMill   BuildingType = 8
	Outpost      BuildingType = 9
	Road         BuildingType = 10 //nolint:deadcode
)

type ActionCategory int

const (
	Essential      ActionCategory = iota
	Expansion      ActionCategory = iota
	ExtraHeat      ActionCategory = iota
	ExtraGathering ActionCategory = iota
	Defence        ActionCategory = iota
)

var CATEGORIES = []ActionCategory{
	Essential,
	Expansion,
	ExtraHeat,
	ExtraGathering,
	Defence,
}
var CATEGORIES_STR = []string{
	"ESSENTIAL",
	"EXPANSION",
	"EXTRA_HEAT",
	"EXTRA_GATHERING",
	"DEFENCE",
}

func (a ActionCategory) String() string {
	return CATEGORIES_STR[int(a)]
}
