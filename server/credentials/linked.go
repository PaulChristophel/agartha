package credentials

import (
	"context"
	"crypto"
	"encoding/pem"
	"errors"
	"fmt"
	"maps"
	"slices"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
	"github.com/PaulChristophel/agartha/server/secretstores"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"
)

// StoreKinds are the kinds of credentials that sign in to a store with the secrets of others. Runs can't
// use them directly.
var StoreKinds = []string{model.CredentialHashiCorpVault, model.CredentialOnePassword, model.CredentialAWSSecrets, model.CredentialAzureKeyVault}

// Connect lets credentials refer to secrets in stores.
func (b *Box) Connect(stores *secretstores.Client) {
	if b != nil {
		b.stores = stores
	}
}

// StoreHosts returns the hosts whose secret stores can be used.
func (b *Box) StoreHosts() []string {
	if b == nil {
		return []string{}
	}
	return b.stores.Hosts()
}

// parts are what each kind needs. A device login needs only one of them.
var parts = map[string][]string{
	model.CredentialVaultPassword: {"password"},
	model.CredentialSSHKey:        {"private_key"},
	model.CredentialGitToken:      {"token"},
	model.CredentialDeviceLogin:   {"password", "become_password"},
}

// CheckReferences validates where the parts of a credential are in a store, and tells which variables the
// credential sets.
func CheckReferences(kind, variable, username, storeKind string, references map[string]string) ([]string, string) {
	allowed := parts[kind]
	if len(references) == 0 {
		return nil, "A reference to a secret is required."
	}
	secret := Secret{Token: "x", Password: "x", Variables: map[string]any{}}
	for _, name := range slices.Sorted(maps.Keys(references)) {
		if kind == model.CredentialVariables {
			secret.Variables[name] = "x"
		} else if !slices.Contains(allowed, name) {
			return nil, fmt.Sprintf("%q is no part of this kind of credential.", name)
		}
		if problem := secretstores.CheckReference(storeKind, references[name]); problem != "" {
			return nil, sentence(name + ": " + problem)
		}
	}
	if kind == model.CredentialSSHKey {
		return []string{}, ""
	}
	return Check(kind, variable, username, secret)
}

func sentence(text string) string { return text + "." }

// Store opens the secret store that a credential signs in to.
func (b *Box) Store(ctx context.Context, credential model.Credential) (secretstores.Store, error) {
	if !slices.Contains(StoreKinds, credential.Kind) || credential.Settings == nil {
		return nil, fmt.Errorf("%s is no secret store", credential.Name)
	}
	if b.stores == nil {
		return nil, errors.New("secret stores are turned off")
	}
	secret, err := b.Open(credential.Kind, credential.Secret)
	if err != nil {
		return nil, err
	}
	return b.stores.Open(ctx, credential.Kind, *credential.Settings, secret.Token)
}

// Secret returns the secret of a credential, from its store if it is in one. The owner must be allowed to
// use the store. Whoever may use the credential needs no access to the store.
func (b *Box) Secret(ctx context.Context, database *gorm.DB, credential model.Credential) (Secret, error) {
	if credential.StoreID == nil {
		return b.Open(credential.Kind, credential.Secret)
	}
	var secret Secret
	var owner model.AuthUser
	if err := database.WithContext(ctx).First(&owner, credential.UserID).Error; err != nil {
		return secret, fmt.Errorf("load the owner: %w", err)
	}
	usable, err := Usable(ctx, database, owner, []uint{*credential.StoreID})
	if errors.Is(err, ErrMissing) {
		return secret, fmt.Errorf("its secret store was deleted or isn't shared with %s any more", owner.Username)
	}
	if err != nil {
		return secret, fmt.Errorf("load the secret store: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, secretstores.Timeout)
	defer cancel()
	store, err := b.Store(ctx, usable[0])
	if err != nil {
		return secret, fmt.Errorf("%s: %w", usable[0].Name, err)
	}
	defer func() {
		closing, cancel := context.WithTimeout(context.WithoutCancel(ctx), secretstores.Timeout/4)
		defer cancel()
		store.Close(closing)
	}()
	for _, name := range slices.Sorted(maps.Keys(credential.References)) {
		value, err := store.Read(ctx, credential.References[name])
		if err != nil {
			return Secret{}, fmt.Errorf("%s: %w", usable[0].Name, err)
		}
		if err := secret.set(credential.Kind, name, value); err != nil {
			return Secret{}, err
		}
	}
	variable := ""
	if len(credential.Names) > 0 {
		variable = credential.Names[0]
	}
	if _, problem := Check(credential.Kind, variable, credential.Username, secret); problem != "" {
		return Secret{}, fmt.Errorf("the secret in %s can't be used. %s", usable[0].Name, problem)
	}
	return secret, nil
}

func (s *Secret) set(kind, name string, value any) error {
	if kind == model.CredentialCustom {
		text, ok := value.(string)
		if !ok {
			return fmt.Errorf("the value for %s is not text", name)
		}
		if s.Fields == nil {
			s.Fields = map[string]string{}
		}
		s.Fields[name] = text
		return nil
	}
	if kind == model.CredentialVariables {
		if s.Variables == nil {
			s.Variables = map[string]any{}
		}
		s.Variables[name] = value
		return nil
	}
	text, ok := value.(string)
	if !ok {
		return fmt.Errorf("the value for %s is not text", name)
	}
	switch name {
	case "password":
		s.Password = text
	case "become_password":
		s.BecomePassword = text
	case "private_key":
		s.PrivateKey = openSSH(text)
	case "token":
		s.Token = text
	}
	return nil
}

// openSSH converts keys in the format PKCS #8, which 1Password returns and some versions of ssh can't read.
func openSSH(text string) string {
	block, _ := pem.Decode([]byte(text))
	if block == nil || block.Type != "PRIVATE KEY" {
		return text
	}
	key, err := ssh.ParseRawPrivateKey([]byte(text))
	if err != nil {
		return text
	}
	converted, err := ssh.MarshalPrivateKey(crypto.PrivateKey(key), "")
	if err != nil {
		return text
	}
	return string(pem.EncodeToMemory(converted))
}
