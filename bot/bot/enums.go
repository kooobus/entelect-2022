package main

type ActionType int

const (
	Scout             ActionType = 1
	Mine                         = 2
	Farm                         = 3
	Lumber                       = 4
	StartCampfire                = 5
	BuildQuarry                  = 6
	BuildFarmersGuild            = 7
	BuildLumberMill              = 8
)

type ResourceType int

const (
	Wood  ResourceType = 1
	Food               = 2
	Stone              = 3
	Gold               = 4
	Heat               = 5
)

type BuildingType int

const (
	Base         BuildingType = 1
	Quarry                    = 6
	FarmersGuild              = 7
	LumberMill                = 8
)
