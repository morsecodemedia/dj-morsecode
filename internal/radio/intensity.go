package radio

type EnergyDirection int

const (
	LowerEnergy  EnergyDirection = -1
	HigherEnergy EnergyDirection = 1
)

// ChooseIntensity chooses the closest available energy level in the requested
// direction while keeping the other session criteria.
func ChooseIntensity(current Station, criteria Criteria, direction EnergyDirection, history History, options ChooseOptions) (Station, bool) {
	if current.Energy < 1 || current.Energy > 5 || (direction != LowerEnergy && direction != HigherEnergy) {
		return Station{}, false
	}
	for energy := current.Energy + int(direction); energy >= 1 && energy <= 5; energy += int(direction) {
		criteria.MinEnergy = energy
		criteria.MaxEnergy = energy
		if station, ok := Choose(criteria, history, options); ok {
			return station, true
		}
	}
	return Station{}, false
}
