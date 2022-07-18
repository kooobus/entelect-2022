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
)

func actionToStr(atype ActionType) string {
	switch atype {
	case Scout:
		return "SCOUT"
	case Mine:
		return "MINE"
	case Farm:
		return "FARM"
	case Lumber:
		return "LUMBER"
	case StartCampfire:
		return "CAMPFIRE"
	case BuildQuarry:
		return "QUARRY"
	case BuildFarmersGuild:
		return "FARMERS_GUILD"
	case BuildLumberMill:
		return "LUMBER_MILL"
	}

	return ""
}

type ResourceType int

const (
	Wood  ResourceType = 1
	Food  ResourceType = 2
	Stone ResourceType = 3
	Gold  ResourceType = 4
	Heat  ResourceType = 5
)

var RESOURCES = []ResourceType{Wood, Food, Stone, Gold, Heat}
var RESOURCES_STR = []string{"WOOD", "FOOD", "STONE", "GOLD", "HEAT"}

type BuildingType int

const (
	Base         BuildingType = 1
	Quarry       BuildingType = 6
	FarmersGuild BuildingType = 7
	LumberMill   BuildingType = 8
)
