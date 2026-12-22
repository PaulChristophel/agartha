// Package preferences stores how each user wants Agartha to look and start.
package preferences

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/PaulChristophel/agartha/server/httputil"
	"github.com/PaulChristophel/agartha/server/logger"
	"github.com/PaulChristophel/agartha/server/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"gorm.io/gorm"
)

const (
	maxBodySize = 16 << 10
	maxTarget   = 1000
	maxTimeout  = 24 * 60 * 60
	// maxCards limits the cards that a dashboard arrangement names.
	maxCards = 64
)

var (
	themes      = []string{"light", "dark", "system"}
	rowsPerPage = []int{0, 25, 50, 100}
	cardID      = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	targetTypes = []string{
		"glob", "pcre", "list", "grain", "grain_pcre", "pillar", "pillar_pcre", "range", "compound",
		"nodegroup", "ipcidr",
	}
)

// Preferences are what a user chose. They only change the web interface.
type Preferences struct {
	Theme string `json:"theme" enums:"light,dark,system"`
	// Target and TargetType fill in new commands and playbook runs.
	Target     string `json:"target" example:"web*"`
	TargetType string `json:"target_type" example:"glob"`
	// Timeout fills in new commands, in seconds. 0 leaves it to Salt.
	Timeout int `json:"timeout" example:"30"`
	// RowsPerPage is the size of tables at first. 0 leaves it to each page.
	RowsPerPage int       `json:"rows_per_page" enums:"0,25,50,100"`
	Dashboard   Dashboard `json:"dashboard"`
}

// Dashboard arranges the cards of the dashboard. Cards that it doesn't name follow in their usual
// order, so that new cards show up. The web interface ignores names it doesn't know.
type Dashboard struct {
	// Order names cards in the order to show them.
	Order []string `json:"order" example:"failures,waiting"`
	// Hidden names cards not to show.
	Hidden []string `json:"hidden" example:"status"`
}

// validCards tells whether the names of cards are valid and each is there once.
func validCards(cards []string) bool {
	if len(cards) > maxCards {
		return false
	}
	seen := map[string]bool{}
	for _, card := range cards {
		if !cardID.MatchString(card) || seen[card] {
			return false
		}
		seen[card] = true
	}
	return true
}

func defaults() Preferences {
	return Preferences{Theme: "light", TargetType: "glob", Dashboard: Dashboard{Order: []string{}, Hidden: []string{}}}
}

// filled gives the lists of the dashboard a value, so that clients get lists rather than null.
func (p Preferences) filled() Preferences {
	if p.Dashboard.Order == nil {
		p.Dashboard.Order = []string{}
	}
	if p.Dashboard.Hidden == nil {
		p.Dashboard.Hidden = []string{}
	}
	return p
}

func (p Preferences) validate() string {
	switch {
	case !slices.Contains(themes, p.Theme):
		return "The theme must be one of " + strings.Join(themes, ", ") + "."
	case !slices.Contains(targetTypes, p.TargetType):
		return "The target type must be one of " + strings.Join(targetTypes, ", ") + "."
	case utf8.RuneCountInString(p.Target) > maxTarget || strings.Contains(p.Target, "\x00"):
		return "The target is too long or not valid."
	case p.Timeout < 0 || p.Timeout > maxTimeout:
		return "The timeout must be between 0 and 86400 seconds."
	case !slices.Contains(rowsPerPage, p.RowsPerPage):
		return "The rows per page must be 0, 25, 50 or 100."
	case !validCards(p.Dashboard.Order) || !validCards(p.Dashboard.Hidden):
		return "The dashboard must name at most 64 cards, each once, in lowercase letters, digits and underscores."
	}
	return ""
}

type handler struct {
	database *gorm.DB
}

// AddRoutes registers the preferences of the signed-in user.
func AddRoutes(rg *gin.RouterGroup, database *gorm.DB) {
	h := handler{database: database}
	rg.GET("/preferences", h.get)
	rg.PUT("/preferences", h.put)
}

// get returns the caller's preferences.
//
// @Summary Get your preferences.
// @Description Returns the preferences of the signed-in user, or the defaults.
// @Tags Preferences
// @Produce json
// @Success 200 {object} Preferences
// @Failure 401 {object} httputil.HTTPError401
// @Failure 500 {object} httputil.HTTPError500
// @Router /api/v1/preferences [get]
// @Security Bearer
func (h handler) get(c *gin.Context) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
		return
	}
	var stored *string
	err := h.database.WithContext(c.Request.Context()).
		Raw(`SELECT settings->>'preferences' FROM user_settings WHERE user_id = ?`, user.ID).
		Scan(&stored).Error
	if err != nil {
		fail(c, "load", err)
		return
	}
	preferences := defaults()
	if stored != nil {
		if json.Unmarshal([]byte(*stored), &preferences) != nil || preferences.validate() != "" {
			preferences = defaults()
		}
	}
	c.JSON(http.StatusOK, preferences.filled())
}

// put replaces the caller's preferences.
//
// @Summary Change your preferences.
// @Description Replaces the preferences of the signed-in user. Missing fields get their defaults.
// @Tags Preferences
// @Accept json
// @Produce json
// @Param preferences body Preferences true "Preferences"
// @Success 200 {object} Preferences
// @Failure 400 {object} httputil.HTTPError400
// @Failure 401 {object} httputil.HTTPError401
// @Failure 500 {object} httputil.HTTPError500
// @Router /api/v1/preferences [put]
// @Security Bearer
func (h handler) put(c *gin.Context) {
	user, ok := middleware.AuthenticatedUser(c)
	if !ok {
		httputil.NewError(c, http.StatusUnauthorized, "User authorization context is missing.")
		return
	}
	preferences := defaults()
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodySize)
	if err := c.ShouldBindJSON(&preferences); err != nil {
		httputil.NewError(c, http.StatusBadRequest, "The preferences are not valid JSON or are too large.")
		return
	}
	preferences.Target = strings.TrimSpace(preferences.Target)
	if message := preferences.validate(); message != "" {
		httputil.NewError(c, http.StatusBadRequest, message)
		return
	}
	encoded, err := json.Marshal(preferences)
	if err != nil {
		fail(c, "save", err)
		return
	}
	// The other settings belong to older versions and stay as they are.
	result := h.database.WithContext(c.Request.Context()).Exec(`
		UPDATE user_settings
		SET settings = CASE WHEN jsonb_typeof(settings) = 'object' THEN settings ELSE '{}'::jsonb END
			|| jsonb_build_object('preferences', ?::jsonb)
		WHERE user_id = ?`, string(encoded), user.ID)
	if result.Error == nil && result.RowsAffected != 1 {
		result.Error = errors.New("user settings row not found")
	}
	if result.Error != nil {
		fail(c, "save", result.Error)
		return
	}
	c.JSON(http.StatusOK, preferences.filled())
}

func fail(c *gin.Context, action string, err error) {
	logger.GetLogger().Error("Failed to "+action+" preferences", zap.Error(err))
	httputil.NewError(c, http.StatusInternalServerError, "Failed to "+action+" your preferences.")
}
