// Package credentials keeps the secrets of playbooks encrypted and hands them to Ansible without
// putting them where Salt keeps jobs and events.
package credentials

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/secretstores"
	"github.com/PaulChristophel/agartha/server/teams"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
)

// ErrMissing tells that a credential doesn't exist or isn't the user's to use.
var ErrMissing = errors.New("doesn't exist or isn't shared with you")

// ErrOff tells that the configuration has no key, so there is no store.
var ErrOff = errors.New("the credential store is off: set credentials.key in the configuration of Agartha")

// PillarKey is where the agartha ext_pillar puts deliveries. The Agartha cache module of Salt
// leaves it out of the cache.
const PillarKey = "agartha_credentials"

// How long a delivery may wait for Ansible. Agartha deletes it as soon as the files are written.
const deliveryLife = 15 * time.Minute

// Secret is the part of a credential that is encrypted. Each kind uses its own fields.
type Secret struct {
	Password   string         `json:"password,omitempty"`
	Variables  map[string]any `json:"variables,omitempty"`
	PrivateKey string         `json:"private_key,omitempty"`
	Token      string         `json:"token,omitempty"`
	// BecomePassword is what sudo asks for on a device, if it isn't Password.
	BecomePassword string `json:"become_password,omitempty"`
	// Fields holds the secret values of a custom credential.
	Fields map[string]string `json:"fields,omitempty"`
}

// Kinds lists the kinds of credentials in the order that the page shows them.
var Kinds = []string{
	model.CredentialVariables, model.CredentialVaultPassword, model.CredentialSSHKey, model.CredentialDeviceLogin, model.CredentialGitToken,
	model.CredentialHashiCorpVault, model.CredentialOnePassword, model.CredentialAWSSecrets, model.CredentialAzureKeyVault, model.CredentialCustom,
}

var variableName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,99}$`)

const (
	maxSecret    = 64 << 10
	maxVariables = 100
)

// Box encrypts and decrypts secrets.
type Box struct {
	aead cipher.AEAD
	// delivery encrypts the deliveries to the Salt master, which has the same key.
	delivery cipher.AEAD
	// stores is nil without secret stores.
	stores *secretstores.Client
}

// NewBox takes the key of the store and the key of the deliveries. It returns nil unless both are
// valid, which turns the store off.
func NewBox(key, deliveryKey []byte) *Box {
	store, delivery := newAEAD(key), newAEAD(deliveryKey)
	if store == nil || delivery == nil {
		return nil
	}
	return &Box{aead: store, delivery: delivery}
}

func newAEAD(key []byte) cipher.AEAD {
	if len(key) != 32 {
		return nil
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil
	}
	return aead
}

// seal encrypts and puts the random nonce in front.
func seal(aead cipher.AEAD, plain, bound []byte) ([]byte, error) {
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return aead.Seal(nonce, nonce, plain, bound), nil
}

// Seal encrypts a secret. The kind is bound to it, so a secret can't pass for another kind.
func (b *Box) Seal(kind string, secret Secret) ([]byte, error) {
	plain, err := json.Marshal(secret)
	if err != nil {
		return nil, err
	}
	return seal(b.aead, plain, []byte(kind))
}

// Open decrypts a secret.
func (b *Box) Open(kind string, sealed []byte) (Secret, error) {
	var secret Secret
	size := b.aead.NonceSize()
	if len(sealed) < size {
		return secret, errors.New("the secret is damaged")
	}
	plain, err := b.aead.Open(nil, sealed[:size], sealed[size:], []byte(kind))
	if err != nil {
		return secret, errors.New("the secret can't be decrypted; was credentials.key changed?")
	}
	return secret, json.Unmarshal(plain, &secret)
}

// Check validates a secret of a kind and tells which variables it sets. A git token sets the
// variable that is named, and the username next to it.
func Check(kind, variable, username string, secret Secret) ([]string, string) {
	switch kind {
	case model.CredentialVaultPassword:
		if secret.Password == "" || len(secret.Password) > 1024 {
			return nil, "A vault password with at most 1024 characters is required."
		}
		return []string{}, ""
	case model.CredentialVariables:
		if len(secret.Variables) == 0 || len(secret.Variables) > maxVariables {
			return nil, fmt.Sprintf("Between 1 and %d variables are required.", maxVariables)
		}
		for name := range secret.Variables {
			if problem := checkName(name); problem != "" {
				return nil, problem
			}
		}
		if encoded, err := json.Marshal(secret.Variables); err != nil || len(encoded) > maxSecret {
			return nil, "The variables are too long."
		}
		return slices.Sorted(maps.Keys(secret.Variables)), ""
	case model.CredentialSSHKey:
		if len(secret.PrivateKey) > maxSecret {
			return nil, "The key is too long."
		}
		if _, err := ssh.ParseRawPrivateKey([]byte(secret.PrivateKey)); err != nil {
			if _, ok := errors.AsType[*ssh.PassphraseMissingError](err); ok {
				return nil, "The key has a passphrase, which Ansible would ask for. Store it without one: ssh-keygen -p -N '' -f <file>."
			}
			return nil, "The private key can't be read. Paste it whole, in OpenSSH or PEM format."
		}
		if utf8.RuneCountInString(username) > 255 {
			return nil, "The username is too long."
		}
		return []string{}, ""
	case model.CredentialDeviceLogin:
		if secret.Password == "" && secret.BecomePassword == "" {
			return nil, "A password is required."
		}
		for _, password := range []string{secret.Password, secret.BecomePassword} {
			if len(password) > 1024 || strings.ContainsAny(password, "\r\n\x00") {
				return nil, "A password has one line with at most 1024 characters."
			}
		}
		if utf8.RuneCountInString(username) > 255 {
			return nil, "The username is too long."
		}
		return []string{}, ""
	case model.CredentialHashiCorpVault, model.CredentialOnePassword, model.CredentialAWSSecrets, model.CredentialAzureKeyVault:
		// Tokens of 1Password hold keys, so they are long.
		if secret.Token == "" || len(secret.Token) > 8192 || strings.ContainsFunc(secret.Token, func(letter rune) bool { return letter <= ' ' || letter > '~' }) {
			return nil, "A token or secret ID without spaces is required."
		}
		return []string{}, ""
	case model.CredentialCustom:
		// The API checks the values against the type.
		return []string{}, ""
	case model.CredentialGitToken:
		if secret.Token == "" || len(secret.Token) > 1024 || strings.ContainsAny(secret.Token, "\r\n") {
			return nil, "A token of one line with at most 1024 characters is required."
		}
		if problem := checkName(variable); problem != "" {
			return nil, problem
		}
		names := []string{variable}
		if username != "" {
			names = append(names, variable+"_username")
		}
		return names, ""
	}
	return nil, "The kind of credential is not known."
}

func checkName(name string) string {
	switch {
	case !variableName.MatchString(name):
		return fmt.Sprintf("%q is no valid variable name: use letters, digits and underscores, not first a digit.", name)
	case strings.HasPrefix(name, "agartha_"):
		return "Variable names starting with agartha_ are reserved."
	}
	return ""
}

// Usable loads the credentials that the user may use: their own and those shared with them. It fails if any
// of the IDs is missing, without telling whether it exists.
func Usable(ctx context.Context, database *gorm.DB, user model.AuthUser, ids []uint) ([]model.Credential, error) {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(ids) == 0 {
		return nil, nil
	}
	var found []model.Credential
	if err := database.WithContext(ctx).Preload("Type").Where("id IN ?", ids).Where(teams.Visible(model.SharedCredential, user.ID)).Order("id").Find(&found).Error; err != nil {
		return nil, err
	}
	for _, id := range ids {
		if !slices.ContainsFunc(found, func(credential model.Credential) bool { return credential.ID == id }) {
			return nil, fmt.Errorf("credential %d %w", id, ErrMissing)
		}
	}
	return found, nil
}

// Bundle is what Ansible gets for one run.
type Bundle struct {
	VaultPassword string
	PrivateKey    string
	// MoreKeys holds the other SSH keys. Only runs from a runner can use several.
	MoreKeys []string
	// User is the user of the SSH keys, unless UsersDiffer.
	User        string
	UsersDiffer bool
	Variables   map[string]any
	// Login holds the variables with which Ansible signs in to devices.
	Login map[string]string
	// Environment holds environment variables of ansible-playbook, from custom credentials.
	Environment map[string]string
	// Files are written for the run, by the variable that gets the path.
	Files map[string]string
}

// Empty tells whether there is nothing to deliver.
func (b Bundle) Empty() bool {
	return b.VaultPassword == "" && b.PrivateKey == "" && len(b.Variables) == 0 && len(b.Login) == 0 && len(b.Environment) == 0 && len(b.Files) == 0
}

// Most SSH servers hang up after six attempts to sign in, one of which may be the password.
const maxKeys = 5

func (b *Bundle) addKey(key, user string) error {
	if b.PrivateKey == "" {
		b.PrivateKey, b.User = key, user
		return nil
	}
	if len(b.MoreKeys)+1 >= maxKeys {
		return fmt.Errorf("a run can use at most %d SSH keys", maxKeys)
	}
	b.MoreKeys = append(b.MoreKeys, key)
	switch {
	case b.UsersDiffer || user == "" || user == b.User:
	case b.User == "":
		b.User = user
	default:
		b.User, b.UsersDiffer = "", true
	}
	return nil
}

// Prepare decrypts the credentials of a run, as the user who starts it may use them.
func Prepare(ctx context.Context, database *gorm.DB, box *Box, user model.AuthUser, ids []uint) (Bundle, error) {
	bundle := Bundle{Variables: map[string]any{}}
	if len(ids) == 0 {
		return bundle, nil
	}
	if box == nil {
		return bundle, ErrOff
	}
	found, err := Usable(ctx, database, user, ids)
	if err != nil {
		return bundle, err
	}
	setBy := map[string]string{}
	set := func(credential model.Credential, name string, value any) error {
		if other, ok := setBy[name]; ok {
			return fmt.Errorf("%s and %s both set the variable %s", other, credential.Name, name)
		}
		setBy[name], bundle.Variables[name] = credential.Name, value
		return nil
	}
	for _, credential := range found {
		if slices.Contains(StoreKinds, credential.Kind) {
			return bundle, fmt.Errorf("%s is a secret store. Use a credential that refers to a secret in it", credential.Name)
		}
		secret, err := box.Secret(ctx, database, credential)
		if err != nil {
			return bundle, fmt.Errorf("%s: %w", credential.Name, err)
		}
		switch credential.Kind {
		case model.CredentialVaultPassword:
			if bundle.VaultPassword != "" {
				return bundle, errors.New("a run can use only one vault password")
			}
			bundle.VaultPassword = secret.Password
		case model.CredentialSSHKey:
			if err := bundle.addKey(strings.TrimSpace(secret.PrivateKey)+"\n", credential.Username); err != nil {
				return bundle, err
			}
		case model.CredentialVariables:
			for _, name := range slices.Sorted(maps.Keys(secret.Variables)) {
				if err := set(credential, name, secret.Variables[name]); err != nil {
					return bundle, err
				}
			}
		case model.CredentialDeviceLogin:
			if bundle.Login != nil {
				return bundle, errors.New("a run can use only one device login")
			}
			bundle.Login = map[string]string{}
			for name, value := range map[string]string{
				"ansible_user": credential.Username, "ansible_password": secret.Password,
				"ansible_become_password": cmp.Or(secret.BecomePassword, secret.Password),
			} {
				// Ansible would take these for templates.
				if strings.Contains(value, "{{") || strings.Contains(value, "{%") || strings.Contains(value, "{#") {
					return bundle, fmt.Errorf("%s has two characters in a row that Ansible takes for a template", credential.Name)
				}
				if value != "" {
					bundle.Login[name] = value
				}
			}
		case model.CredentialCustom:
			if err := bundle.addCustom(credential, secret, set); err != nil {
				return bundle, err
			}
		case model.CredentialGitToken:
			if len(credential.Names) == 0 {
				return bundle, fmt.Errorf("%s names no variable", credential.Name)
			}
			if err := set(credential, credential.Names[0], secret.Token); err != nil {
				return bundle, err
			}
			if credential.Username != "" {
				if err := set(credential, credential.Names[0]+"_username", credential.Username); err != nil {
					return bundle, err
				}
			}
		}
	}
	return bundle, nil
}

// The files of a delivery. Ansible reads them where the run writes them.
const (
	VaultFile     = "vault"
	KeyFile       = "key"
	VariablesFile = "variables.json"
	LoginFile     = "login.json"
	// EnvironmentFile holds environment variables, which only runs through program.py set.
	EnvironmentFile = "environment.json"
	// FilesFile tells program.py which variable gets the path of which file.
	FilesFile  = "files.json"
	filePrefix = "file-"
)

// Payload holds the contents of the files to write, by file name. With dir, the variables of files get
// their paths in that folder; otherwise program.py sets them.
func (b Bundle) Payload(dir string) (map[string]string, error) {
	payload := map[string]string{}
	if len(b.Files) > 0 {
		paths := map[string]string{}
		for i, name := range slices.Sorted(maps.Keys(b.Files)) {
			file := fmt.Sprintf("%s%d", filePrefix, i+1)
			payload[file], paths[name] = b.Files[name], file
		}
		if dir == "" {
			encoded, err := json.Marshal(paths)
			if err != nil {
				return nil, err
			}
			payload[FilesFile] = string(encoded)
		} else {
			b.Variables = maps.Clone(b.Variables)
			if b.Variables == nil {
				b.Variables = map[string]any{}
			}
			for name, file := range paths {
				b.Variables[name] = dir + "/" + file
			}
		}
	}
	if len(b.Environment) > 0 {
		encoded, err := json.Marshal(b.Environment)
		if err != nil {
			return nil, err
		}
		payload[EnvironmentFile] = string(encoded)
	}
	if b.VaultPassword != "" {
		payload[VaultFile] = b.VaultPassword + "\n"
	}
	if b.PrivateKey != "" {
		payload[KeyFile] = b.PrivateKey
	}
	for i, key := range b.MoreKeys {
		payload[fmt.Sprintf("%s-%d", KeyFile, i+2)] = key
	}
	if len(b.Variables) > 0 {
		encoded, err := json.Marshal(b.Variables)
		if err != nil {
			return nil, err
		}
		payload[VariablesFile] = string(encoded)
	}
	if len(b.Login) > 0 {
		encoded, err := json.Marshal(b.Login)
		if err != nil {
			return nil, err
		}
		payload[LoginFile] = string(encoded)
	}
	return payload, nil
}

// sealPayload encrypts the files of a delivery for the Salt master. The ID and the minions are
// bound to it, so a changed row can't hand the secrets to another minion.
// extras/pillar/agartha.py and server/runs/master/program.py decrypt it.
func (b *Box) sealPayload(id string, minions []string, payload map[string]string) (map[string]string, error) {
	plain, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	bound := strings.Join(append([]string{id}, minions...), "\n")
	sealed, err := seal(b.delivery, plain, []byte(bound))
	if err != nil {
		return nil, err
	}
	return map[string]string{"sealed": base64.StdEncoding.EncodeToString(sealed)}, nil
}

// Deliver stores the encrypted payload for a short time, for the minions or for the master if none
// are named. With dirOf, the variables of files get their paths in the folder of the delivery. It
// returns the ID and the payload.
func (b *Box) Deliver(ctx context.Context, database *gorm.DB, bundle Bundle, minions []string, dirOf func(string) string) (string, map[string]string, error) {
	if b == nil {
		return "", nil, ErrOff
	}
	random := make([]byte, 16)
	if _, err := rand.Read(random); err != nil {
		return "", nil, err
	}
	id, dir := hex.EncodeToString(random), ""
	if dirOf != nil {
		dir = dirOf(id)
	}
	payload, err := bundle.Payload(dir)
	if err != nil {
		return "", nil, err
	}
	if minions == nil {
		minions = []string{}
	}
	sealed, err := b.sealPayload(id, minions, payload)
	if err != nil {
		return "", nil, err
	}
	delivery := model.CredentialDelivery{ID: id, Minions: minions, Payload: sealed, ExpiresAt: time.Now().Add(deliveryLife)}
	return delivery.ID, payload, database.WithContext(ctx).Create(&delivery).Error
}

// Withdraw deletes a delivery.
func Withdraw(ctx context.Context, database *gorm.DB, id string) error {
	return database.WithContext(ctx).Delete(&model.CredentialDelivery{ID: id}).Error
}

// Sweep deletes deliveries that nobody picked up.
func Sweep(ctx context.Context, database *gorm.DB) error {
	return database.WithContext(ctx).Where("expires_at < now()").Delete(&model.CredentialDelivery{}).Error
}
