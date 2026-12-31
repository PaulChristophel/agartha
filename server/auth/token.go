package auth

import (
	"context"
	"encoding/xml"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/logger"
	"gorm.io/gorm"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/teams"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/middleware"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"go.uber.org/zap"
)

type credentials struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
	Method   string `json:"method" binding:"required"`
	// Code is the second factor, if the account has one: from the authenticator app, or a recovery
	// code.
	Code string `json:"code,omitempty" example:"123456"`
}

type Token struct {
	Token string `json:"token" example:"Bearer foo.bar.blah"`
}

type CASServiceResponse struct {
	XMLName               xml.Name               `xml:"serviceResponse"`
	AuthenticationSuccess *AuthenticationSuccess `xml:"authenticationSuccess"`
}

type AuthenticationSuccess struct {
	User       string `xml:"user"`
	Attributes struct {
		GivenName string `xml:"givenName"`
		Surname   string `xml:"sn"`
		Mail      string `xml:"mail"`
		Email     string `xml:"email"`
	} `xml:"attributes"`
}

type AuthMethods struct {
	AuthMethods []string `json:"auth_methods" example:"local"`
	// OIDCName is what to call the OpenID Connect provider.
	OIDCName string `json:"oidc_name,omitempty" example:"single sign-on"`
}

const (
	authSessionCookieName = "agarthaAuthSession"
	legacyAuthCookiePath  = "/auth"
)

// Get auth methods
//
//	@Summary		Gets the list of available auth methods.
//	@Description	Gets the list of available auth methods.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	AuthMethods
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		403	{object}	httputil.HTTPError403
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/auth/method [get]
func GetMethod(c *gin.Context) {
	authMethods := make([]string, 0, len(enabledMethods))
	for _, method := range []string{"local", "ldap", "cas", "oidc"} {
		if _, enabled := enabledMethods[method]; enabled {
			authMethods = append(authMethods, method)
		}
	}

	methods := AuthMethods{AuthMethods: authMethods}
	if _, enabled := enabledMethods["oidc"]; enabled {
		methods.OIDCName = oidcOptions.Name
	}
	c.JSON(http.StatusOK, methods)
}

// Token generate a new jwt token
//
//	@Summary		Creates a new jwt token for the specified user.
//	@Description	Creates a new jwt token for the specified user. If the account has a second factor, a request without code gets 401 with two_factor set to code; send the same request with the code then. If the account needs a second factor and has none, two_factor is setup; see /auth/two_factor/setup.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			credentials	body		credentials	true	"Credentials"
//	@Success		200			{object}	Token
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	SecondFactorError
//	@Failure		403			{object}	httputil.HTTPError403
//	@Failure		429			{object}	SecondFactorError
//	@Failure		500			{object}	httputil.HTTPError500
//	@router			/auth/token [post]
func RetrieveToken(c *gin.Context) {
	started := secondFactors().Clock()
	creds, userData, ok := checkPassword(c)
	if !ok {
		return
	}
	user, failure := account(c, userData, creds.Method)
	if failure != nil {
		httputil.NewError(c, failure.status, failure.message)
		return
	}
	// Nothing of a session may exist before this.
	if !checkSecondFactor(c, user, creds) {
		return
	}
	token, failure := startSession(c, user, userData, creds.Method, started)
	if failure != nil {
		httputil.NewError(c, failure.status, failure.message)
		return
	}
	c.JSON(http.StatusOK, Token{Token: "Bearer " + token})
}

// checkPassword reads a sign-in from the request and checks its password. If that fails, it has
// answered.
func checkPassword(c *gin.Context) (creds credentials, user userData, ok bool) {
	record := audit.From(c)
	if err := c.ShouldBindJSON(&creds); err != nil {
		// Nobody tried to sign in.
		record.Skip()
		httputil.NewError(c, http.StatusBadRequest, "Missing username or password.")
		return creds, user, false
	}

	record.SetSignIn(creds.Username, creds.Method)
	attempt, wait := signInLimit.begin(creds.Username, creds.Method, c.ClientIP())
	if wait > 0 {
		record.Fail("too many failed sign-ins")
		c.Header("Retry-After", strconv.Itoa(inSeconds(wait)))
		httputil.NewError(c, http.StatusTooManyRequests, "Too many failed sign-ins. Wait a minute, then try again.")
		return creds, user, false
	}
	user, err := auth(creds, c)
	attempt.end(err)
	if err != nil {
		reason := failureReason(err)
		record.Fail(reason)
		logger.GetLogger().Sugar().Errorf("Error authenticating user %s: %s", creds.Username, reason)
		httputil.NewError(c, http.StatusUnauthorized, "Invalid credentials.")
		return creds, user, false
	}
	return creds, user, true
}

// signInError is a sign-in that failed after the identity was proven.
type signInError struct {
	status  int
	message string
	// code tells the sign-in page what to explain after single sign-on.
	code string
}

func (e *signInError) Error() string { return e.message }

// signIn starts the session of a user whom a sign-in service sent, and adds the user if needed. The
// service may ask for a second factor itself, so this doesn't.
func signIn(c *gin.Context, userData userData, method string) (string, *signInError) {
	started := secondFactors().Clock()
	user, failure := account(c, userData, method)
	if failure != nil {
		return "", failure
	}
	return startSession(c, user, userData, method, started)
}

// account returns the account of a user whose password or single sign-on was right, and adds it if
// needed. Whoever has a password may still lack the second factor.
func account(c *gin.Context, userData userData, method string) (user model.AuthUser, failure *signInError) {
	sugar := logger.GetLogger().Sugar()
	db := db.DB
	authenticatedUsername := userData.Username
	if authenticatedUsername == "" {
		sugar.Errorf("Authentication provider %s returned an empty username", method)
		return user, &signInError{http.StatusUnauthorized, "Invalid credentials.", ssoFailed}
	}

	// Check if user exists and handle accordingly
	result := db.Where("username = ?", authenticatedUsername).First(&user)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		// Create new user if not exist
		user = model.AuthUser{
			Username:    authenticatedUsername,
			Password:    "", // Store a hashed password or omit if password shouldn't be stored
			FirstName:   userData.FirstName,
			LastName:    userData.LastName,
			Email:       userData.Email,
			IsSuperuser: false,
			IsStaff:     false,
			IsActive:    true,
			DateJoined:  time.Now(),
		}
		if err := db.Create(&user).Error; err != nil {
			sugar.Errorf("Failed to create authenticated user %s: %v", authenticatedUsername, err)
			return user, &signInError{http.StatusInternalServerError, "Failed to create user.", ssoFailed}
		}
	} else if result.Error != nil {
		sugar.Errorf("Database error: %v", result.Error)
		return user, &signInError{http.StatusInternalServerError, "Database error.", ssoFailed}
	} else {
		if !user.IsActive {
			return user, &signInError{http.StatusUnauthorized, "User account is inactive.", ssoInactive}
		}
		if user.TokensOnly {
			return user, &signInError{http.StatusForbidden, "This account can only use API tokens.", ssoTokensOnly}
		}
		if (method == "cas" || method == "oidc") && user.Password != "" && !strings.HasPrefix(user.Password, "!") {
			// Someone with the same name at the sign-in service must not take over a local account,
			// which may belong to a superuser.
			return user, &signInError{http.StatusForbidden, "This username belongs to a local account.", ssoLocal}
		}
	}
	audit.From(c).SetUser(user.ID, user.Username)
	return user, nil
}

// startSession signs a user in who has proven everything. The session counts from started, which is
// before the checks, so that it ends if the second factor changed meanwhile.
func startSession(c *gin.Context, user model.AuthUser, userData userData, method string, started time.Time) (string, *signInError) {
	sugar := logger.GetLogger().Sugar()
	db := db.DB
	authenticatedUsername := user.Username
	if err := db.Model(&model.AuthUser{}).Where("id = ?", user.ID).Update("last_login", time.Now()).Error; err != nil {
		sugar.Errorf("Failed to update authenticated user %s: %v", authenticatedUsername, err)
		return "", &signInError{http.StatusInternalServerError, "Failed to update user.", ssoFailed}
	}
	updateGroups(c.Request.Context(), db, user, userData, method)

	// Create JWT token
	maxAge := (time.Hour * 8)
	utime := time.Now().Add(maxAge).Unix()
	claims := jwt.MapClaims{
		"username": authenticatedUsername,
		"user_id":  user.ID,
		"exp":      utime,
		// Milliseconds, unlike iat, to tell sessions from before a change of the second factor.
		"signed_in": started.UnixMilli(),
		// "expires_at": utime,
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString(jwtSecret)
	if err != nil {
		sugar.Errorf("Error signing token: %v", err)
		return "", &signInError{http.StatusInternalServerError, "Failed to generate token.", ssoFailed}
	}

	// Create session and save session data to session_user_map
	session := sessions.Default(c)
	// A Salt token of whoever was signed in before must not stay.
	session.Clear()
	session.Set("auth_method", method)
	session.Set("username", authenticatedUsername)
	session.Set("user_id", user.ID)
	session.Set("signed_in", started.UnixMilli())
	session.Set("exp", strconv.FormatInt(utime, 10))
	session.Set("auth_token", "Bearer "+tokenString)
	// session.Set("expires_at", strconv.FormatInt(utime, 10))
	if err := session.Save(); err != nil {
		sugar.Errorf("Failed to save session: %v", err)
		return "", &signInError{http.StatusInternalServerError, "Failed to save session.", ssoFailed}
	}

	// Check if a session map already exists for the session ID
	var sessionMap model.SessionUserMap
	findResult := db.Where("session_id = ?", session.ID()).First(&sessionMap)
	if findResult.Error != nil && !errors.Is(findResult.Error, gorm.ErrRecordNotFound) {
		sugar.Errorf("Error retrieving session map: %v", findResult.Error)
		return "", &signInError{http.StatusInternalServerError, "Database error during session map retrieval.", ssoFailed}
	}

	if findResult.RowsAffected == 0 { // No existing session map, create a new one
		sessionMap = model.SessionUserMap{
			SessionID: session.ID(),
			UserID:    user.ID,
			CreatedAt: time.Now(),
		}
		if err := db.Create(&sessionMap).Error; err != nil {
			sugar.Errorf("Failed to create session map: %v", err)
			return "", &signInError{http.StatusInternalServerError, "Failed to save session map.", ssoFailed}
		}
	} else if sessionMap.UserID != user.ID {
		// Someone else signed in with the same browser.
		if err := db.Model(&sessionMap).Update("user_id", user.ID).Error; err != nil {
			sugar.Errorf("Failed to update session map: %v", err)
			return "", &signInError{http.StatusInternalServerError, "Failed to save session map.", ssoFailed}
		}
	}

	var settings model.UserSettings
	result := db.Where("user_id = ?", user.ID).First(&settings)
	if errors.Is(result.Error, gorm.ErrRecordNotFound) {
		// Create new user if not exist
		settings = model.UserSettings{
			UserID:          user.ID,
			Created:         time.Now(),
			SaltPermissions: `[]`,
		}
		err := settings.SetSettingsFromJSON("")
		if err != nil {
			sugar.Errorf("Error setting default user settings: %v", err)
			return "", &signInError{http.StatusInternalServerError, "Database error during creation", ssoFailed}
		}
		// Here we use a raw SQL query to insert with the crypt function
		sql := `INSERT INTO user_settings (user_id, token, created, salt_permissions, settings)
                VALUES (?, crypt(?, gen_salt('bf', 8)), ?, ?, ?)
                RETURNING user_id;`
		err = db.Raw(sql, settings.UserID, model.SaltPassword("Bearer "+tokenString), settings.Created, settings.SaltPermissions, settings.Settings).Scan(&settings.UserID).Error
		if err != nil {
			sugar.Errorf("Error inserting user settings with hashed token: %v", err)
			return "", &signInError{http.StatusInternalServerError, "Database error during creation", ssoFailed}
		}

	} else if result.Error != nil {
		sugar.Errorf("Database error: %v", result.Error)
		return "", &signInError{http.StatusInternalServerError, "Database error.", ssoFailed}
	} else {
		sql := `UPDATE user_settings SET token = crypt(?, gen_salt('bf', 8)) WHERE user_id = ?`
		err := db.Exec(sql, model.SaltPassword("Bearer "+tokenString), user.ID).Error
		if err != nil {
			sugar.Errorf("Error updating user settings with hashed token: %v", err)
			return "", &signInError{http.StatusInternalServerError, "Database error during update", ssoFailed}
		}
	}

	// Older releases created this cookie without an explicit Path while handling
	// /auth/token, so browsers defaulted it to /auth. Remove that legacy cookie
	// after saving the current Path=/ session; otherwise it shadows the current
	// cookie on /auth/session after logout.
	expireLegacyAuthCookie(c)
	return tokenString, nil
}

// updateGroups stores the LDAP groups of a user, which make them a member of teams. If the directory
// can't be reached, the groups of the last sign-in stay.
func updateGroups(ctx context.Context, database *gorm.DB, user model.AuthUser, data userData, method string) {
	if (method == "cas" || method == "oidc") && ldapOptions.Configured() {
		// Salt looks up these users in the directory by the same name.
		groups, err := ldapGroups(user.Username)
		if err != nil {
			logger.GetLogger().Warn("Failed to look up the LDAP groups of a user", zap.String("user", user.Username), zap.Error(err))
			return
		}
		data.Groups, data.GroupsKnown = groups, true
	}
	if !data.GroupsKnown {
		return
	}
	if err := teams.SetGroups(ctx, database, user.ID, data.Groups); err != nil {
		logger.GetLogger().Error("Failed to store the LDAP groups of a user", zap.String("user", user.Username), zap.Error(err))
	}
}

// failureReason explains a failed sign-in in the audit log. The address in a CAS error holds the
// ticket, so it is left out.
func failureReason(err error) string {
	if request, ok := errors.AsType[*url.Error](err); ok {
		return "the sign-in service could not be reached: " + request.Err.Error()
	}
	return err.Error()
}

// GetSession returns the active user associated with the HttpOnly session cookie.
func GetSession(c *gin.Context) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "Authentication session is unavailable.")
		return
	}
	c.JSON(http.StatusOK, user)
}

// Logout expires the browser session and removes all server-side credentials. With single logout,
// the answer says where the browser must go to end the session of the sign-in service too.
func Logout(c *gin.Context) {
	session := sessions.Default(c)
	method, _ := session.Get("auth_method").(string)
	record := audit.From(c)
	username, _ := session.Get("username").(string)
	if userID, ok := session.Get("user_id").(uint); ok && username != "" {
		record.SetUser(userID, username)
		record.Describe("Sign out")
	} else {
		record.Skip()
	}
	session.Clear()
	session.Options(sessions.Options{
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   sessionCookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	if err := session.Save(); err != nil {
		httputil.NewError(c, http.StatusInternalServerError, "Failed to clear authentication session.")
		return
	}
	expireLegacyAuthCookie(c)
	if target := singleLogoutURL(method); target != "" {
		c.JSON(http.StatusOK, gin.H{"logout_url": target})
		return
	}
	c.Status(http.StatusNoContent)
}

func expireLegacyAuthCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     authSessionCookieName,
		Value:    "",
		Path:     legacyAuthCookiePath,
		Expires:  time.Unix(1, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   sessionCookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

// // Authenticate authenticates and authorizes a user against an LDAP server
// func authenticate(username, password string) error {
// 	// Connection to the LDAP server
// 	l, err := ldap.DialURL(viper.GetString("ldap_server"))
// 	if err != nil {
// 		return fmt.Errorf("failed to connect: %w", err)
// 	}
// 	ldapDomain := viper.GetString("ldap_domain_default") // Domain suffix
// 	// Ensure username has the domain suffix
// 	if !strings.HasSuffix(username, ldapDomain) {
// 		username += "@" + ldapDomain
// 	}
// 	defer l.Close()

// 	// Attempt to bind with the given username and password for authentication
// 	err = l.Bind(username, password)
// 	if err != nil {
// 		return fmt.Errorf("failed to bind: %w", err)
// 	}

// 	// Rebind as a service account with permissions to search
// 	serviceUser := viper.GetString("ldap_user")
// 	servicePassword := viper.GetString("ldap_password")
// 	err = l.Bind(serviceUser, servicePassword)
// 	if err != nil {
// 		return fmt.Errorf("failed to bind as service user: %w", err)
// 	}

// 	// Authorization: check that the user satisfies the LDAP filter
// 	filter := fmt.Sprintf(viper.GetString("ldap_filter"), username)
// 	searchRequest := ldap.NewSearchRequest(
// 		viper.GetString("ldap_base_dn"), // The base dn to search
// 		ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 0, false,
// 		filter,
// 		[]string{"dn"}, // A list attributes to retrieve
// 		nil,
// 	)

// 	sr, err := l.Search(searchRequest)
// 	if err != nil {
// 		return fmt.Errorf("failed to execute search: %w", err)
// 	}

// 	if len(sr.Entries) != 1 {
// 		return fmt.Errorf("user does not exist or too many entries returned")
// 	}

// 	return nil
// }
