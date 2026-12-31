package auth

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/PaulChristophel/agartha/server/audit"
	"github.com/PaulChristophel/agartha/server/config"
	storedcredentials "github.com/PaulChristophel/agartha/server/credentials"
	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/twofactor"
	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// What a sign-in with a right password still lacks.
const (
	needsCode  = "code"
	needsSetup = "setup"
)

// SecondFactorError is the answer to a sign-in that failed.
type SecondFactorError struct {
	Code    int    `json:"code" example:"401"`
	Message string `json:"message" example:"Enter the code from your authenticator app."`
	// TwoFactor tells what is missing if the password was right: code or setup.
	TwoFactor string `json:"two_factor,omitempty" example:"code" enums:"code,setup"`
}

// SecondFactorStatus is what users see of their own second factor.
type SecondFactorStatus struct {
	// Available tells whether a second factor can be set up here.
	Available bool `json:"available"`
	Enabled   bool `json:"enabled"`
	Required  bool `json:"required"`
	// RecoveryCodes is how many are left.
	RecoveryCodes int `json:"recovery_codes" example:"10"`
	// Methods are those that ask for the second factor: local, ldap or both.
	Methods []string `json:"methods" example:"ldap"`
}

// RecoveryCodes are shown once.
type RecoveryCodes struct {
	RecoveryCodes []string `json:"recovery_codes" example:"abcd-efgh-ijkl-mnop"`
	// Token is the new access token, because older ones ended.
	Token string `json:"token,omitempty" example:"Bearer foo.bar.blah"`
}

// CodeInput proves that someone has the second factor.
type CodeInput struct {
	Code string `json:"code" binding:"required" example:"123456"`
}

var (
	secondFactorBox *storedcredentials.Box
	// secondFactorClock is replaced in tests.
	secondFactorClock func() time.Time
	twoFactorPolicy   = func() string { return config.Current().Auth.RequireTwoFactor }
)

// SetTwoFactor sets what encrypts the secrets of the authenticator apps. Without it, nobody can set
// up a second factor.
func SetTwoFactor(box *storedcredentials.Box) { secondFactorBox = box }

func secondFactors() twofactor.Store {
	return twofactor.Store{Database: db.DB, Box: secondFactorBox, Now: secondFactorClock}
}

// asksForCode tells whether a way to sign in asks for the second factor. The services for single
// sign-on have their own.
func asksForCode(method string) bool { return method == "local" || method == "ldap" }

// checkSecondFactor tells whether a user with the right password may sign in. Otherwise it has
// answered.
func checkSecondFactor(c *gin.Context, user model.AuthUser, creds credentials) bool {
	if !asksForCode(creds.Method) {
		return true
	}
	record := audit.From(c)
	enabled, err := secondFactors().Get(c.Request.Context(), user.ID)
	switch {
	case err != nil:
		failSecondFactor(c, "check the second factor", err)
		return false
	case enabled == nil:
		if !twofactor.Required(twoFactorPolicy(), user) {
			return true
		}
		record.SetAction("auth.password")
		record.Describe("Right password, but no second factor yet")
		refuse(c, http.StatusUnauthorized, "This account needs an authenticator app. Sign in on the website to set it up.", needsSetup)
		return false
	case creds.Code == "":
		// Without another entry soon after, someone else may have the password.
		record.SetAction("auth.password")
		record.Describe("Right password, waiting for the second factor")
		refuse(c, http.StatusUnauthorized, "Enter the code from your authenticator app.", needsCode)
		return false
	}
	recovery, err := secondFactors().Check(c.Request.Context(), user.ID, creds.Code)
	if err != nil {
		answerCode(c, http.StatusUnauthorized, err)
		return false
	}
	if recovery {
		record.Describe("Sign in with a recovery code")
	}
	return true
}

// setupSecondFactor makes a secret for the authenticator app. It counts once a code proves that the
// app has it.
//
//	@Summary		Set up a second factor.
//	@Description	Checks the password of a local or LDAP account and returns a new secret for an authenticator app. Nothing changes until /auth/two_factor/enable gets a code from the app.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			credentials	body		credentials	true	"Credentials"
//	@Success		200			{object}	twofactor.Setup
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		409			{object}	httputil.HTTPError
//	@Failure		429			{object}	httputil.HTTPError429
//	@Failure		500			{object}	httputil.HTTPError500
//	@Failure		503			{object}	httputil.HTTPError
//	@router			/auth/two_factor/setup [post]
func setupSecondFactor(c *gin.Context) {
	_, _, user, ok := passwordForSetup(c, "Start setting up the second factor")
	if !ok {
		return
	}
	setup, err := secondFactors().Begin(c.Request.Context(), user)
	if err != nil {
		answerCode(c, http.StatusBadRequest, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, setup)
}

// enableSecondFactor turns the second factor on and signs in.
//
//	@Summary		Turn on the second factor.
//	@Description	Checks the password and a first code from the authenticator app, turns the second factor on, ends the other sessions of the account and signs in. The recovery codes are shown only once.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			credentials	body		credentials	true	"Credentials with the code"
//	@Success		200			{object}	RecoveryCodes
//	@Failure		400			{object}	httputil.HTTPError400
//	@Failure		401			{object}	httputil.HTTPError401
//	@Failure		409			{object}	httputil.HTTPError
//	@Failure		429			{object}	httputil.HTTPError429
//	@Failure		500			{object}	httputil.HTTPError500
//	@Failure		503			{object}	httputil.HTTPError
//	@router			/auth/two_factor/enable [post]
func enableSecondFactor(c *gin.Context) {
	creds, data, user, ok := passwordForSetup(c, "Turn on the second factor")
	if !ok {
		return
	}
	codes, err := secondFactors().Enable(c.Request.Context(), user.ID, creds.Code)
	if err != nil {
		answerCode(c, http.StatusBadRequest, err)
		return
	}
	continueSession(c, user, data, creds.Method, codes)
}

func passwordForSetup(c *gin.Context, summary string) (creds credentials, data userData, user model.AuthUser, ok bool) {
	creds, data, ok = checkPassword(c)
	if !ok {
		return creds, data, user, false
	}
	if !asksForCode(creds.Method) {
		httputil.NewError(c, http.StatusBadRequest, "Only local and LDAP accounts have a second factor here.")
		return creds, data, user, false
	}
	user, failure := account(c, data, creds.Method)
	if failure != nil {
		httputil.NewError(c, failure.status, failure.message)
		return creds, data, user, false
	}
	audit.From(c).Describe("%s", summary)
	return creds, data, user, true
}

// secondFactorStatus tells users about their own second factor.
//
//	@Summary		Show the second factor.
//	@Description	Tells whether the signed-in user has a second factor, needs one and how many recovery codes are left.
//	@Tags			Auth
//	@Produce		json
//	@Success		200	{object}	SecondFactorStatus
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/auth/two_factor [get]
//	@Security		Bearer
func secondFactorStatus(c *gin.Context) {
	user, ok := sessionUser(c)
	if !ok {
		return
	}
	status := SecondFactorStatus{Required: twofactor.Required(twoFactorPolicy(), user), Methods: []string{}}
	for _, method := range []string{"local", "ldap"} {
		_, enabled := enabledMethods[method]
		// A password makes it a local account.
		if enabled && (method == "ldap" || user.Password != "") {
			status.Methods = append(status.Methods, method)
		}
	}
	status.Available = secondFactorBox != nil && len(status.Methods) > 0
	row, err := secondFactors().Get(c.Request.Context(), user.ID)
	if err != nil {
		failSecondFactor(c, "load the second factor", err)
		return
	}
	if row != nil {
		status.Enabled, status.RecoveryCodes = true, len(row.RecoveryCodes)
	}
	c.JSON(http.StatusOK, status)
}

// disableSecondFactor turns the second factor off.
//
//	@Summary		Turn off the second factor.
//	@Description	Needs a code from the authenticator app or a recovery code. The other sessions of the account end. If the account needs a second factor, this session ends too, and the next sign-in sets up a new one; the answer is 204 then.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			code	body		CodeInput	true	"Code"
//	@Success		200		{object}	Token
//	@Success		204
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		409	{object}	httputil.HTTPError
//	@Failure		429	{object}	httputil.HTTPError429
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/auth/two_factor/disable [post]
//	@Security		Bearer
func disableSecondFactor(c *gin.Context) {
	user, input, ok := codeOfUser(c, "Turn off the second factor")
	if !ok {
		return
	}
	if err := secondFactors().Disable(c.Request.Context(), user.ID, input.Code); err != nil {
		answerCode(c, http.StatusBadRequest, err)
		return
	}
	if twofactor.Required(twoFactorPolicy(), user) {
		c.Status(http.StatusNoContent)
		return
	}
	method, _ := sessions.Default(c).Get("auth_method").(string)
	continueSession(c, user, userData{}, method, nil)
}

// renewRecoveryCodes replaces the recovery codes.
//
//	@Summary		Make new recovery codes.
//	@Description	Needs a code from the authenticator app or a recovery code. The old recovery codes stop working. The new ones are shown only once.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			code	body		CodeInput	true	"Code"
//	@Success		200		{object}	RecoveryCodes
//	@Failure		400		{object}	httputil.HTTPError400
//	@Failure		401		{object}	httputil.HTTPError401
//	@Failure		409		{object}	httputil.HTTPError
//	@Failure		429		{object}	httputil.HTTPError429
//	@Failure		500		{object}	httputil.HTTPError500
//	@router			/auth/two_factor/recovery_codes [post]
//	@Security		Bearer
func renewRecoveryCodes(c *gin.Context) {
	user, input, ok := codeOfUser(c, "Make new recovery codes")
	if !ok {
		return
	}
	codes, err := secondFactors().Renew(c.Request.Context(), user.ID, input.Code)
	if err != nil {
		answerCode(c, http.StatusBadRequest, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(http.StatusOK, RecoveryCodes{RecoveryCodes: codes})
}

func sessionUser(c *gin.Context) (model.AuthUser, bool) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "Authentication session is unavailable.")
	}
	return user, ok
}

func codeOfUser(c *gin.Context, summary string) (user model.AuthUser, input CodeInput, ok bool) {
	if user, ok = sessionUser(c); !ok {
		return user, input, false
	}
	record := audit.From(c)
	record.SetUser(user.ID, user.Username)
	record.Describe("%s", summary)
	if err := c.ShouldBindJSON(&input); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "Send a code from the authenticator app or a recovery code as code.")
		return user, input, false
	}
	return user, input, true
}

// continueSession replaces the session that a change of the second factor ended.
func continueSession(c *gin.Context, user model.AuthUser, data userData, method string, codes []string) {
	token, failure := startSession(c, user, data, method, secondFactors().Clock())
	c.Header("Cache-Control", "no-store")
	if failure != nil {
		// The change is done, so the recovery codes must be shown all the same.
		logger.GetLogger().Error("Failed to continue a session after a change of the second factor", zap.String("reason", failure.message))
		if codes == nil {
			c.Status(http.StatusNoContent)
			return
		}
		c.JSON(http.StatusOK, RecoveryCodes{RecoveryCodes: codes})
		return
	}
	if codes == nil {
		c.JSON(http.StatusOK, Token{Token: "Bearer " + token})
		return
	}
	c.JSON(http.StatusOK, RecoveryCodes{RecoveryCodes: codes, Token: "Bearer " + token})
}

// answerCode explains why a code didn't do. wrong is the status for a wrong code: only at the
// sign-in does it mean that nobody is signed in.
func answerCode(c *gin.Context, wrong int, err error) {
	wait, blocked := errors.AsType[*twofactor.WaitError](err)
	switch {
	case blocked:
		c.Header("Retry-After", strconv.Itoa(inSeconds(wait.For)))
		minutes := int(math.Ceil(wait.For.Minutes()))
		unit := "minutes"
		if minutes == 1 {
			unit = "minute"
		}
		refuse(c, http.StatusTooManyRequests, fmt.Sprintf("Too many wrong codes. Wait %d %s, or use a recovery code.", minutes, unit), needsCode)
	case errors.Is(err, twofactor.ErrWrong):
		refuse(c, wrong, "The code is wrong or was used before. Wait for the next one, and check the clock of your phone.", needsCode)
	case errors.Is(err, twofactor.ErrOn):
		httputil.NewError(c, http.StatusConflict, "The second factor is on already.")
	case errors.Is(err, twofactor.ErrOff):
		httputil.NewError(c, http.StatusConflict, "The second factor is off or wasn't set up yet. Start again.")
	case errors.Is(err, twofactor.ErrNoKey):
		httputil.NewError(c, http.StatusServiceUnavailable, "Authenticator apps need credentials.key in the configuration of Agartha, which isn't set. Recovery codes still work.")
	default:
		failSecondFactor(c, "check the code", err)
	}
}

func refuse(c *gin.Context, status int, message, missing string) {
	c.Set(httputil.ErrorMessageKey, message)
	c.JSON(status, SecondFactorError{Code: status, Message: message, TwoFactor: missing})
}

func failSecondFactor(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action, zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+".")
}
