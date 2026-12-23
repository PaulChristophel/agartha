package config

import "fmt"

// maxRefreshHours is a week.
const maxRefreshHours = 168

// ConformityOptions set how the conformity data is kept up to date.
type ConformityOptions struct {
	// RefreshHours is how old the data may get before Agartha collects it again. 0 leaves that to
	// people.
	RefreshHours int `mapstructure:"refresh_hours" yaml:"refresh_hours"`
}

func (o ConformityOptions) validate() error {
	if o.RefreshHours < 0 || o.RefreshHours > maxRefreshHours {
		return fmt.Errorf("conformity.refresh_hours must be between 0 and %d", maxRefreshHours)
	}
	return nil
}
