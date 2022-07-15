package main

type Bot struct {
	id  string
	pos Position

	state *State
}

func (b *Bot) updateState(s *State) {
	b.state = s
}
