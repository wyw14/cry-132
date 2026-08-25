package spool

import "errors"

func (h *Hardware) Clamp(axisID, runID string) (AxisState, error) {
	return h.update(axisID, func(axis *AxisState) error {
		if runID == "" || (axis.RunID != "" && axis.RunID != runID) {
			return errors.New("spool axis belongs to another run")
		}
		axis.RunID = runID
		axis.ClampClosed = true
		return nil
	})
}

func (h *Hardware) Connect(axisID, runID string, generation uint64) (AxisState, error) {
	return h.update(axisID, func(axis *AxisState) error {
		if runID == "" || generation == 0 {
			return errors.New("spool connection identity is incomplete")
		}
		if axis.RunID != "" && axis.RunID != runID {
			return errors.New("spool axis belongs to another run")
		}
		axis.RunID = runID
		axis.Generation = generation
		axis.Connected = true
		return nil
	})
}

func (h *Hardware) TakeTension(axisID string, tension float64) (AxisState, error) {
	return h.update(axisID, func(axis *AxisState) error {
		if !axis.Connected || !axis.ClampClosed {
			return errors.New("spool path is not connected and clamped")
		}
		if tension <= 0 {
			return errors.New("spool tension must be positive")
		}
		axis.Tension = tension
		return nil
	})
}

func (h *Hardware) Start(axisID string) (AxisState, error) {
	return h.update(axisID, func(axis *AxisState) error {
		if !axis.Connected || !axis.ClampClosed || axis.Tension <= 0 {
			return errors.New("spool axis is not ready to run")
		}
		axis.Running = true
		return nil
	})
}

func (h *Hardware) Stop(axisID string) (AxisState, error) {
	return h.update(axisID, func(axis *AxisState) error {
		axis.Running = false
		axis.Tension = 0
		return nil
	})
}

func (h *Hardware) Disconnect(axisID string) (AxisState, error) {
	return h.update(axisID, func(axis *AxisState) error {
		if axis.Running {
			return errors.New("running spool axis cannot disconnect")
		}
		axis.Connected = false
		axis.ClampClosed = false
		axis.RunID = ""
		axis.Generation++
		return nil
	})
}
