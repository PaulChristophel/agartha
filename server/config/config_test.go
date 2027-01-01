package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewConfigUsesSecureSessionCookiesByDefault(t *testing.T) {
	require.True(t, NewConfig().HTTP.CookieSecure)
}

func validConfig() Config {
	config := *NewConfig()
	config.HTTP.Secret = "a-unique-secret-with-at-least-32-characters"
	config.Auth.Methods = []string{"local"}
	config.DB.Password = "a-unique-database-password"
	return config
}

func TestValidateForServeAcceptsCompleteConfiguration(t *testing.T) {
	config := validConfig()
	require.NoError(t, config.ValidateForServe())
}

func TestValidateForServeRejectsUnsafeCredentialsAndTimeouts(t *testing.T) {
	config := validConfig()
	config.HTTP.Secret = "mysecret"
	config.DB.Password = "password"
	config.HTTP.ReadTimeout = 0

	err := config.ValidateForServe()
	require.ErrorContains(t, err, "http.secret")
	require.ErrorContains(t, err, "db.password")
	require.ErrorContains(t, err, "http.read_timeout")
}

func TestValidateForServeRejectsIncompleteLDAPConfiguration(t *testing.T) {
	config := validConfig()
	config.Auth.Methods = []string{"local", "ldap"}
	config.LDAP.Server = "ldaps://directory.example.test:636"
	config.LDAP.Password = "password"
	config.LDAP.BaseDN = ""

	err := config.ValidateForServe()
	require.ErrorContains(t, err, "ldap.password")
	require.ErrorContains(t, err, "ldap.base_dn")
}

func TestValidateForServeRejectsIncompleteCASConfiguration(t *testing.T) {
	config := validConfig()
	config.Auth.Methods = []string{"cas"}
	config.CAS.Server = "https://login.example.test/cas"
	config.CAS.ServiceURL = ""

	err := config.ValidateForServe()
	require.ErrorContains(t, err, "cas.service_url")
}

func TestValidateForServeRejectsExampleAuthenticationEndpoints(t *testing.T) {
	config := validConfig()
	config.Auth.Methods = []string{"ldap", "cas"}
	config.LDAP.Server = "ldaps://ldap.example.com"
	config.LDAP.Password = "a-real-looking-service-password"
	config.LDAP.Filter = "(sAMAccountName=%s)"

	err := config.ValidateForServe()
	require.ErrorContains(t, err, "ldap.server must not use an example.com placeholder host")
	require.ErrorContains(t, err, "cas.server must not use an example.com placeholder host")
}

func TestEffectiveAuthMethodsRejectsUnsupportedProvider(t *testing.T) {
	config := validConfig()
	config.Auth.Methods = []string{"local", "saml"}

	_, err := config.EffectiveAuthMethods()
	require.ErrorContains(t, err, "unsupported method")
}

func TestEffectiveAuthMethodsRequiresExplicitProvider(t *testing.T) {
	config := validConfig()
	config.Auth.Methods = nil

	_, err := config.EffectiveAuthMethods()
	require.ErrorContains(t, err, "must enable at least one authentication method")
}

func TestValidateDatabaseRejectsInvalidRetryPolicy(t *testing.T) {
	config := validConfig()
	config.DB.RetryAttempts = 0
	config.DB.RetryInitialBackoff = 2 * time.Second
	config.DB.RetryMaxBackoff = time.Second
	config.DB.RetryMultiplier = 0.5

	err := config.ValidateDatabase()
	require.ErrorContains(t, err, "db.retry_attempts")
	require.ErrorContains(t, err, "db.retry_max_backoff")
	require.ErrorContains(t, err, "db.retry_multiplier")
}

func TestDatabasePoolLimits(t *testing.T) {
	for _, limit := range []int{0, 2, 20} {
		config := validConfig()
		config.DB.MaxOpenConnections = limit
		require.NoError(t, config.ValidateDatabase(), limit)
	}
	for _, limit := range []int{-1, 1} {
		config := validConfig()
		config.DB.MaxOpenConnections = limit
		require.ErrorContains(t, config.ValidateDatabase(), "db.max_open_connections", limit)
	}
	config := validConfig()
	config.DB.MaxIdleConnections = -1
	config.DB.ConnectionMaxLifetime = -time.Second
	config.DB.ConnectionMaxIdleTime = -time.Second
	err := config.ValidateDatabase()
	require.ErrorContains(t, err, "db.max_idle_connections")
	require.ErrorContains(t, err, "db.connection_max_lifetime")
	require.ErrorContains(t, err, "db.connection_max_idle_time")
}

func TestInitConfigReadsPoolLimitsFromTheEnvironment(t *testing.T) {
	originalConfig := AgarthaConfig
	t.Cleanup(func() { AgarthaConfig = originalConfig })
	t.Setenv("AGARTHA_DB_MAX_OPEN_CONNECTIONS", "12")
	t.Setenv("AGARTHA_DB_CONNECTION_MAX_LIFETIME", "10m")

	require.NoError(t, InitConfig())
	require.Equal(t, 12, AgarthaConfig.DB.MaxOpenConnections)
	require.Equal(t, 5, AgarthaConfig.DB.MaxIdleConnections)
	require.Equal(t, 10*time.Minute, AgarthaConfig.DB.ConnectionMaxLifetime)
	require.Equal(t, 5*time.Minute, AgarthaConfig.DB.ConnectionMaxIdleTime)
}

func TestValidateForServeRequiresCompleteTLSConfiguration(t *testing.T) {
	config := validConfig()
	config.HTTP.TLSCertFile = "/cert.pem"

	require.ErrorContains(t, config.ValidateForServe(), "tls_cert_file and http.tls_key_file")
}

func TestValidateForServeRejectsInvalidTrustedProxy(t *testing.T) {
	config := validConfig()
	config.HTTP.TrustedProxies = []string{"10.0.0.0/8", "not-a-network"}

	require.ErrorContains(t, config.ValidateForServe(), "http.trusted_proxies")
}

func TestInitConfigDecodesDurationAndAuthMethodEnvironmentValues(t *testing.T) {
	originalConfig := AgarthaConfig
	t.Cleanup(func() { AgarthaConfig = originalConfig })
	t.Setenv("AGARTHA_HTTP_READ_TIMEOUT", "17s")
	t.Setenv("AGARTHA_AUTH_METHODS", "local,ldap")

	require.NoError(t, InitConfig())
	require.Equal(t, 17*time.Second, AgarthaConfig.HTTP.ReadTimeout)
	require.Equal(t, []string{"local", "ldap"}, AgarthaConfig.Auth.Methods)
}

func TestValidateForServeChecksSingleSignOn(t *testing.T) {
	config := validConfig()
	config.Auth.Methods = []string{"cas", "oidc"}
	config.CAS.Server = "https://login.example.test/cas"
	config.CAS.ServiceURL = "https://agartha.example.test/cas"
	config.OIDC.Issuer = "https://login.example.test/oidc"
	config.OIDC.RedirectURL = "https://agartha.example.test/auth/oidc/callback"
	config.OIDC.ClientID = "agartha"
	require.NoError(t, config.ValidateForServe())

	config.CAS.ServiceURL = "https://agartha.example.test/"
	config.OIDC.Issuer = "http://login.example.test/oidc"
	config.OIDC.ClientSecret = "REPLACE_WITH_OIDC_CLIENT_SECRET"
	config.OIDC.ClientID = ""
	config.OIDC.Scopes = []string{"profile"}
	err := config.ValidateForServe()
	require.ErrorContains(t, err, "cas.service_url must end in /cas")
	require.ErrorContains(t, err, "oidc.issuer must use https")
	require.ErrorContains(t, err, "oidc.client_secret")
	require.ErrorContains(t, err, "oidc.client_id")
	require.ErrorContains(t, err, "oidc.scopes")

	config = validConfig()
	config.HTTP.CookieSecure = false
	config.Auth.Methods = []string{"oidc"}
	config.OIDC.Issuer = "http://login.example.test/oidc"
	config.OIDC.RedirectURL = "http://localhost:8080/auth/oidc/callback"
	config.OIDC.ClientID = "agartha"
	require.NoError(t, config.ValidateForServe())
}

func TestValidateForServeChecksNotifications(t *testing.T) {
	config := validConfig()
	config.Notifications.URL = "https://agartha.example.test"
	config.Notifications.Email.Server = "smtp.example.test:587"
	config.Notifications.Email.From = "Agartha <agartha@example.test>"
	config.Notifications.Channels = []NotificationChannel{
		{Name: "Mail", Type: ChannelEmail, To: []string{"ops@example.test"}},
		{Name: "Teams", Type: ChannelTeams, URL: "https://hooks.example.test/secret"},
	}
	require.NoError(t, config.ValidateForServe())

	config.Notifications.Email.Server = ""
	config.Notifications.Channels = append(config.Notifications.Channels,
		NotificationChannel{Name: "Teams", Type: ChannelSlack, URL: "http://hooks.example.test/secret"},
		NotificationChannel{Name: "@me", Type: "pager"},
	)
	err := config.ValidateForServe()
	for _, message := range []string{"channels[0] needs", "used twice", "channels[2].url must be an absolute https URL", "channels[3].name", "channels[3].type"} {
		require.ErrorContains(t, err, message)
	}
	require.NotContains(t, err.Error(), "secret")
}

func TestAPITokenLimits(t *testing.T) {
	for _, test := range []struct {
		options APITokenOptions
		valid   bool
	}{
		{APITokenOptions{MaxDays: 365, DefaultDays: 90}, true},
		{APITokenOptions{MaxDays: 0, DefaultDays: 0}, true},
		{APITokenOptions{MaxDays: 0, DefaultDays: 30}, true},
		{APITokenOptions{MaxDays: 30, DefaultDays: 0}, false},
		{APITokenOptions{MaxDays: 30, DefaultDays: 90}, false},
		{APITokenOptions{MaxDays: -1, DefaultDays: 0}, false},
		{APITokenOptions{MaxDays: 4000, DefaultDays: 90}, false},
	} {
		if err := test.options.validate(); (err == nil) != test.valid {
			t.Errorf("%+v: got %v", test.options, err)
		}
	}
}
