package main

type Action struct {
	Type   ActionType `json:"type"`
	Target string     `json:"id"`
	Units  int        `json:"units"`
}

type Bot struct {
	id  string
	pos Position

	state *State
}

func (b *Bot) updateState(s *State) {
	b.state = s
	// TODO action tracking
	// TODO pending resource calculation
}

func (b *Bot) getActions() []Action {
	todo := make([]Action, 0)

	if b.state.availableUnits > 0 {
		todo = append(todo, Action{
			Type:   Scout,
			Target: b.state.scoutTowers[0].id,
			Units:  1,
		})
	}

	return todo
}
