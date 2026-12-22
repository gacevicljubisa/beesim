package scenario

// applyDefaults sets the default values of the fields that the file leaves out.
func (s *Scenario) applyDefaults() {
	for _, g := range s.Network.NodeGroups {
		if g.Fault != nil && g.Fault.MissingShare == 0 {
			g.Fault.MissingShare = 0.5
		}
	}
	m := &s.Model
	if m.Credit == "" {
		m.Credit = CreditOff
	}
	if m.CreditThreshold == 0 {
		m.CreditThreshold = 13_500_000
	}
	if m.CreditRefreshRate == 0 {
		m.CreditRefreshRate = 4_500_000
	}
	if m.HealthyShare == 0 {
		m.HealthyShare = 0.32
	}
	if len(s.Seeds) == 0 {
		s.Seeds = []int64{1}
	}
}
