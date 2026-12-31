package config

import (
	"errors"
	"time"
)

type DBOptions struct {
	Host                string        `mapstructure:"host" yaml:"host"`
	DBName              string        `mapstructure:"db_name" yaml:"db_name"`
	User                string        `mapstructure:"user" yaml:"user"`
	Password            string        `mapstructure:"password" yaml:"password"`
	Port                int           `mapstructure:"port" yaml:"port"`
	SSLMode             string        `mapstructure:"sslmode" yaml:"sslmode"`
	Type                string        `mapstructure:"type" yaml:"type"`
	Tables              SaltDBTables  `mapstructure:"tables" yaml:"tables"`
	RetryAttempts       int           `mapstructure:"retry_attempts" yaml:"retry_attempts"`
	RetryInitialBackoff time.Duration `mapstructure:"retry_initial_backoff" yaml:"retry_initial_backoff"`
	RetryMaxBackoff     time.Duration `mapstructure:"retry_max_backoff" yaml:"retry_max_backoff"`
	RetryMultiplier     float64       `mapstructure:"retry_multiplier" yaml:"retry_multiplier"`

	// MaxOpenConnections is how many connections one server opens at most. 0 means no limit.
	MaxOpenConnections int `mapstructure:"max_open_connections" yaml:"max_open_connections"`
	// MaxIdleConnections is how many of them stay open while nothing uses them.
	MaxIdleConnections int `mapstructure:"max_idle_connections" yaml:"max_idle_connections"`
	// ConnectionMaxLifetime is how old a connection gets. 0 means no limit.
	ConnectionMaxLifetime time.Duration `mapstructure:"connection_max_lifetime" yaml:"connection_max_lifetime"`
	// ConnectionMaxIdleTime is how long an unused connection stays open. 0 means no limit.
	ConnectionMaxIdleTime time.Duration `mapstructure:"connection_max_idle_time" yaml:"connection_max_idle_time"`
}

func (o DBOptions) validatePool() error {
	var errs []error
	if o.MaxOpenConnections < 0 || o.MaxOpenConnections == 1 {
		// A sign-in to Salt holds one connection for a lock and needs another one.
		errs = append(errs, errors.New("db.max_open_connections must be 0 (no limit) or at least 2"))
	}
	if o.MaxIdleConnections < 0 {
		errs = append(errs, errors.New("db.max_idle_connections must be at least 0"))
	}
	if o.ConnectionMaxLifetime < 0 {
		errs = append(errs, errors.New("db.connection_max_lifetime must be at least 0"))
	}
	if o.ConnectionMaxIdleTime < 0 {
		errs = append(errs, errors.New("db.connection_max_idle_time must be at least 0"))
	}
	return errors.Join(errs...)
}

type SaltDBTables struct {
	JIDs        string `mapstructure:"jids" yaml:"jids"`
	SaltCache   string `mapstructure:"salt_cache" yaml:"salt_cache"`
	SaltKeys    string `mapstructure:"salt_keys" yaml:"salt_keys"`
	SaltReturns string `mapstructure:"salt_returns" yaml:"salt_returns"`
	SaltEvents  string `mapstructure:"salt_events" yaml:"salt_events"`
	UseJSONB    bool   `mapstructure:"use_jsonb" yaml:"use_jsonb"`
}
