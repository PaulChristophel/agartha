package secretstores

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// vault reads the key/value engines of HashiCorp Vault, or of OpenBao.
type vault struct {
	api
	// login tells that Agartha made the token, and has to revoke it.
	login bool
	// read keeps the secrets, since several fields often come from the same one.
	read map[string]map[string]any
}

func openVault(ctx context.Context, api api, settings Settings, secret string) (Store, error) {
	v := &vault{api: api, read: map[string]map[string]any{}}
	v.header.Set("X-Vault-Request", "true")
	if settings.Namespace != "" {
		v.header.Set("X-Vault-Namespace", settings.Namespace)
	}
	if settings.Auth != AuthAppRole {
		v.header.Set("X-Vault-Token", secret)
		return v, nil
	}
	mount, err := segments(settings.Mount)
	if err != nil {
		return nil, err
	}
	var answer struct {
		Auth struct {
			Token string `json:"client_token"`
		} `json:"auth"`
	}
	path := append(append([]string{"v1", "auth"}, mount...), "login")
	err = v.call(ctx, http.MethodPost, path, nil, map[string]string{"role_id": settings.RoleID, "secret_id": secret}, &answer)
	if answered(err, http.StatusBadRequest, http.StatusForbidden) || (err == nil && answer.Auth.Token == "") {
		return nil, fmt.Errorf("the vault on %s refused the AppRole", v.address.Host)
	}
	if err != nil {
		return nil, v.explain(err)
	}
	v.login = true
	v.header.Set("X-Vault-Token", answer.Auth.Token)
	return v, nil
}

func (v *vault) explain(err error) error {
	switch {
	case answered(err, http.StatusServiceUnavailable):
		return fmt.Errorf("the vault on %s is sealed or unavailable", v.address.Host)
	case answered(err, http.StatusForbidden):
		return fmt.Errorf("the vault on %s refused the token, or it may not read this", v.address.Host)
	}
	return err
}

func (v *vault) Verify(ctx context.Context) error {
	if v.login {
		return nil
	}
	return v.explain(v.call(ctx, http.MethodGet, []string{"v1", "auth", "token", "lookup-self"}, nil, nil, nil))
}

func (v *vault) Close(ctx context.Context) {
	if v.login {
		// It expires on its own if this fails. Batch tokens can't be revoked.
		_ = v.call(ctx, http.MethodPost, []string{"v1", "auth", "token", "revoke-self"}, nil, nil, nil)
	}
}

func parseVaultReference(reference string) ([]string, string, error) {
	at := strings.LastIndex(reference, "#")
	if at < 0 || at == len(reference)-1 {
		return nil, "", errors.New("write a reference to HashiCorp Vault as path#field, such as secret/web/db#password")
	}
	path, err := segments(strings.Trim(reference[:at], "/"))
	if err != nil || len(path) < 2 {
		return nil, "", errors.New("the path of a reference starts with the mount of the secrets engine, such as secret/web/db#password")
	}
	return path, reference[at+1:], nil
}

func (v *vault) Read(ctx context.Context, reference string) (any, error) {
	path, field, err := parseVaultReference(reference)
	if err != nil {
		return nil, err
	}
	name := strings.Join(path, "/")
	fields, found := v.read[name]
	if !found {
		if fields, err = v.secret(ctx, path); err != nil {
			return nil, fmt.Errorf("%s: %w", name, v.explain(err))
		}
		v.read[name] = fields
	}
	value, found := fields[field]
	if !found {
		return nil, fmt.Errorf("%s has no field %q", name, field)
	}
	return value, nil
}

func (v *vault) secret(ctx context.Context, path []string) (map[string]any, error) {
	// This is how the vault command finds out where the engine starts and which version it has.
	var mount struct {
		Data struct {
			Path    string            `json:"path"`
			Type    string            `json:"type"`
			Options map[string]string `json:"options"`
		} `json:"data"`
	}
	if err := v.call(ctx, http.MethodGet, append([]string{"v1", "sys", "internal", "ui", "mounts"}, path...), nil, nil, &mount); err != nil {
		return nil, err
	}
	engine := strings.Split(strings.Trim(mount.Data.Path, "/"), "/")
	if mount.Data.Type != "kv" && mount.Data.Type != "generic" {
		return nil, errors.New("only key/value secrets can be read")
	}
	if len(engine) >= len(path) {
		return nil, errors.New("the path names a secrets engine instead of a secret in it")
	}
	missing := errors.New("there is no such secret")
	full := append([]string{"v1"}, path...)
	if mount.Data.Options["version"] == "2" {
		full = append(append(append([]string{"v1"}, path[:len(engine)]...), "data"), path[len(engine):]...)
		var answer struct {
			Data struct {
				Data map[string]any `json:"data"`
			} `json:"data"`
		}
		err := v.call(ctx, http.MethodGet, full, nil, nil, &answer)
		if answered(err, http.StatusNotFound) || (err == nil && answer.Data.Data == nil) {
			return nil, missing
		}
		return answer.Data.Data, err
	}
	var answer struct {
		Data map[string]any `json:"data"`
	}
	err := v.call(ctx, http.MethodGet, full, nil, nil, &answer)
	if answered(err, http.StatusNotFound) {
		return nil, missing
	}
	return answer.Data, err
}
