package service

import (
	"github.com/wyw14/cry-132/internal/capstan"
	"github.com/wyw14/cry-132/internal/diameter"
)

// capstanStatusPort adapts the capstan controller to the spool changeover's
// traction-wheel status port. The traction wheel is the capstan; its current
// command epoch and stable flag are the actual status the shift record needs.
type capstanStatusPort struct {
	capstan *capstan.Controller
}

func (p *capstanStatusPort) CapstanStatus(runID string) (epoch uint64, stable bool, ok bool) {
	command, ok := p.capstan.Current(runID)
	if !ok {
		return 0, false, false
	}
	return command.Epoch, command.Stable, true
}

// diameterLoopPort adapts the diameter coordinator to the spool changeover's
// diameter-and-tension closed-loop status port. The diameter window's stable
// flag is the diameter side of the closed loop.
type diameterLoopPort struct {
	diameter *diameter.Coordinator
}

func (p *diameterLoopPort) DiameterStable(runID string) (stable bool, ok bool) {
	window, ok := p.diameter.Window(runID)
	if !ok {
		return false, false
	}
	return window.Stable, true
}
