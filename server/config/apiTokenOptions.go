package config

import "fmt"

// MaxAPITokenDays is the longest that an API token can last when it has an end.
const MaxAPITokenDays = 3650

// APITokenOptions limit how long the API tokens of users last.
type APITokenOptions struct {
	// MaxDays is the longest that a token lasts. Tokens older than that stop working, even if they
	// were created while the limit was higher. 0 allows tokens that never expire.
	MaxDays int `mapstructure:"max_days" yaml:"max_days"`
	// DefaultDays is the lifetime that the page suggests. 0 suggests no end, if MaxDays allows it.
	DefaultDays int `mapstructure:"default_days" yaml:"default_days"`
}

func (o APITokenOptions) validate() error {
	switch {
	case o.MaxDays < 0 || o.MaxDays > MaxAPITokenDays:
		return fmt.Errorf("api_tokens.max_days must be between 0 and %d", MaxAPITokenDays)
	case o.DefaultDays < 0 || o.DefaultDays > MaxAPITokenDays:
		return fmt.Errorf("api_tokens.default_days must be between 0 and %d", MaxAPITokenDays)
	case o.MaxDays > 0 && (o.DefaultDays == 0 || o.DefaultDays > o.MaxDays):
		return fmt.Errorf("api_tokens.default_days must be between 1 and api_tokens.max_days (%d)", o.MaxDays)
	}
	return nil
}
