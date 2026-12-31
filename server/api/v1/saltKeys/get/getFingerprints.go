package saltKeys

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"

	"github.com/PaulChristophel/agartha/server/db"
	"github.com/PaulChristophel/agartha/server/httputil"
	model "github.com/PaulChristophel/agartha/server/model/salt"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// FingerprintsRequest names the minions whose keys to look up.
type FingerprintsRequest struct {
	Minions []string `json:"minions" binding:"required"`
}

// FingerprintsResponse holds the fingerprints of keys by minion, grouped like Salt's key.finger.
// A minion can have several denied keys.
type FingerprintsResponse struct {
	Minions         map[string]string   `json:"minions"`
	MinionsPre      map[string]string   `json:"minions_pre"`
	MinionsRejected map[string]string   `json:"minions_rejected"`
	MinionsDenied   map[string][]string `json:"minions_denied"`
}

// GetFingerprints calculates the fingerprints of minion keys from the salt_keys table.
//
//	@Summary		Retrieve the fingerprints of minion keys.
//	@Description	Return the SHA-256 fingerprints of keys in salt_keys, grouped by state. They equal those of Salt's key.finger with its default hash_type. Nothing is asked of the Salt master.
//	@Tags			SaltKeys
//	@Accept			json
//	@Produce		json
//	@Success		200	{object}	FingerprintsResponse
//	@Failure		400	{object}	httputil.HTTPError400
//	@Failure		401	{object}	httputil.HTTPError401
//	@Failure		404	{object}	httputil.HTTPError404
//	@Failure		500	{object}	httputil.HTTPError500
//	@router			/api/v1/salt_keys/minion_keys/fingerprints [post]
//	@Param			req	body	FingerprintsRequest	true	"Minions to look up."
//	@Security		Bearer
func GetFingerprints(c *gin.Context) {
	var req FingerprintsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httputil.NewError(c, http.StatusBadRequest, err.Error())
		return
	}
	found, err := fingerprints(db.DB.WithContext(c.Request.Context()).Table(table), req.Minions)
	if err != nil {
		writeSaltKeysError(c, err)
		return
	}
	c.JSON(http.StatusOK, found)
}

func fingerprints(dbConn *gorm.DB, minions []string) (FingerprintsResponse, error) {
	found := FingerprintsResponse{
		Minions:         map[string]string{},
		MinionsPre:      map[string]string{},
		MinionsRejected: map[string]string{},
		MinionsDenied:   map[string][]string{},
	}
	if err := ensureSaltKeysTable(dbConn); err != nil {
		return found, err
	}
	if len(minions) == 0 {
		return found, nil
	}
	var rows []model.SaltKey
	if err := dbConn.Where("bank IN ? AND psql_key IN ?", []string{keysBank, deniedBank}, minions).Find(&rows).Error; err != nil {
		return found, err
	}
	for _, row := range rows {
		if row.Bank == deniedBank {
			for _, key := range deniedKeys(row.Data.Data) {
				found.MinionsDenied[row.PSQLKey] = append(found.MinionsDenied[row.PSQLKey], fingerprint(key))
			}
			continue
		}
		data, _ := row.Data.Data.(map[string]any)
		key, _ := data["pub"].(string)
		if key == "" {
			continue
		}
		switch keyState(row.Data.Data) {
		case "accepted":
			found.Minions[row.PSQLKey] = fingerprint(key)
		case "pending":
			found.MinionsPre[row.PSQLKey] = fingerprint(key)
		case "rejected":
			found.MinionsRejected[row.PSQLKey] = fingerprint(key)
		}
	}
	return found, nil
}

// deniedKeys reads the keys of the bank for denied ones, which has a list of them for each minion.
func deniedKeys(data any) []string {
	items, isList := data.([]any)
	if !isList {
		items = []any{data}
	}
	keys := []string{}
	for _, item := range items {
		if key, _ := item.(string); key != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// fingerprint hashes a public key like pem_finger in Salt, which leaves out the first and last line
// of a PEM file, empty lines and the difference between line endings.
func fingerprint(key string) string {
	hashed := []byte(key)
	lines := bytes.Split(bytes.ReplaceAll(hashed, []byte("\r\n"), []byte("\n")), []byte("\n"))
	lines = slices.DeleteFunc(lines, func(line []byte) bool { return len(bytes.TrimSpace(line)) == 0 })
	if last := len(lines) - 1; last > 0 &&
		bytes.HasPrefix(bytes.TrimSpace(lines[0]), []byte("-----BEGIN")) &&
		bytes.HasPrefix(bytes.TrimSpace(lines[last]), []byte("-----END")) {
		hashed = nil
		for _, line := range lines[1:last] {
			hashed = append(append(hashed, line...), '\n')
		}
	}
	sum := sha256.Sum256(hashed)
	pairs := make([]string, len(sum))
	for i := range sum {
		pairs[i] = hex.EncodeToString(sum[i : i+1])
	}
	return strings.Join(pairs, ":")
}
