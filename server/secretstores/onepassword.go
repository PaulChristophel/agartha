package secretstores

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	onepassword "github.com/1password/onepassword-sdk-go"
)

// itemReference is a secret reference of 1Password: op://vault/item/[section/]field.
type itemReference struct {
	vault, item, section, field string
	attributes                  url.Values
}

func parseItemReference(reference string) (itemReference, error) {
	invalid := errors.New("write a reference to 1Password as op://vault/item/field or op://vault/item/section/field")
	rest, found := strings.CutPrefix(reference, "op://")
	if !found || strings.ContainsFunc(rest, control) {
		return itemReference{}, invalid
	}
	rest, query, _ := strings.Cut(rest, "?")
	attributes, err := url.ParseQuery(query)
	if err != nil {
		return itemReference{}, invalid
	}
	parts := strings.Split(rest, "/")
	for _, part := range parts {
		if strings.TrimSpace(part) == "" || strings.ContainsAny(part, `"\`) {
			return itemReference{}, invalid
		}
	}
	switch len(parts) {
	case 3:
		return itemReference{parts[0], parts[1], "", parts[2], attributes}, nil
	case 4:
		return itemReference{parts[0], parts[1], parts[2], parts[3], attributes}, nil
	}
	return itemReference{}, invalid
}

// connect reads from a 1Password Connect server.
type connect struct {
	api
	items map[string]*connectItem
}

type connectItem struct {
	Fields []struct {
		ID      string `json:"id"`
		Label   string `json:"label"`
		Value   string `json:"value"`
		Section struct {
			ID string `json:"id"`
		} `json:"section"`
	} `json:"fields"`
	Sections []struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"sections"`
}

func (c *connect) explain(err error) error {
	if answered(err, http.StatusUnauthorized, http.StatusForbidden) {
		return fmt.Errorf("the Connect server on %s refused the token, or it may not read this", c.address.Host)
	}
	return err
}

func (c *connect) Verify(ctx context.Context) error {
	return c.explain(c.call(ctx, http.MethodGet, []string{"v1", "vaults"}, nil, nil, nil))
}

func (c *connect) Close(context.Context) {}

var itemID = regexp.MustCompile(`^[a-z0-9]{26}$`)

// find returns the ID of the vault or item with a name. IDs can be used as names.
func (c *connect) find(ctx context.Context, path []string, attribute, name, what string) (string, error) {
	var found []struct {
		ID string `json:"id"`
	}
	err := c.call(ctx, http.MethodGet, path, url.Values{"filter": {attribute + ` eq "` + name + `"`}}, nil, &found)
	switch {
	case err != nil:
		return "", c.explain(err)
	case len(found) == 1:
		return found[0].ID, nil
	case len(found) > 1:
		return "", fmt.Errorf("there are several %ss named %q. Use the ID instead", what, name)
	case itemID.MatchString(name):
		return name, nil
	}
	return "", fmt.Errorf("there is no %s %q, or the token may not read it", what, name)
}

func (c *connect) Read(ctx context.Context, reference string) (any, error) {
	wanted, err := parseItemReference(reference)
	if err != nil {
		return nil, err
	}
	for name := range wanted.attributes {
		// Agartha brings SSH keys into the format of OpenSSH anyway.
		if name != "ssh-format" {
			return nil, fmt.Errorf("a Connect server can't read the attribute %q", name)
		}
	}
	key := wanted.vault + "/" + wanted.item
	item := c.items[key]
	if item == nil {
		vault, err := c.find(ctx, []string{"v1", "vaults"}, "name", wanted.vault, "vault")
		if err != nil {
			return nil, err
		}
		id, err := c.find(ctx, []string{"v1", "vaults", vault, "items"}, "title", wanted.item, "item")
		if err != nil {
			return nil, err
		}
		item = &connectItem{}
		if err := c.call(ctx, http.MethodGet, []string{"v1", "vaults", vault, "items", id}, nil, nil, item); err != nil {
			if answered(err, http.StatusNotFound) {
				return nil, fmt.Errorf("there is no item %q", wanted.item)
			}
			return nil, c.explain(err)
		}
		c.items[key] = item
	}
	return item.field(wanted)
}

func (i *connectItem) field(wanted itemReference) (any, error) {
	sections := map[string]string{}
	for _, section := range i.Sections {
		sections[section.ID] = section.Label
	}
	var values []string
	for _, field := range i.Fields {
		if !strings.EqualFold(field.ID, wanted.field) && !strings.EqualFold(field.Label, wanted.field) {
			continue
		}
		if wanted.section != "" && !strings.EqualFold(field.Section.ID, wanted.section) && !strings.EqualFold(sections[field.Section.ID], wanted.section) {
			continue
		}
		values = append(values, field.Value)
	}
	switch len(values) {
	case 0:
		return nil, fmt.Errorf("%q has no field %q", wanted.item, wanted.field)
	case 1:
		return values[0], nil
	}
	return nil, fmt.Errorf("%q has several fields %q. Name the section too", wanted.item, wanted.field)
}

// serviceAccount reads from 1Password itself.
type serviceAccount struct{ client *onepassword.Client }

// signInHost returns the host that is part of the token of a service account.
func signInHost(token string) string {
	encoded, found := strings.CutPrefix(token, "ops_")
	if !found {
		return ""
	}
	encoded = strings.NewReplacer("+", "-", "/", "_").Replace(strings.TrimRight(encoded, "="))
	var content struct {
		Address string `json:"signInAddress"`
	}
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil || json.Unmarshal(decoded, &content) != nil {
		return ""
	}
	address := strings.TrimPrefix(content.Address, "https://")
	host, _, _ := strings.Cut(address, "/")
	return host
}

func (c *Client) openServiceAccount(ctx context.Context, token string) (Store, error) {
	host := signInHost(token)
	if host == "" {
		return nil, errors.New("this is no token of a 1Password service account, which starts with ops_. The token of a Connect server needs its address too")
	}
	if err := c.check(host); err != nil {
		return nil, err
	}
	client, err := within(ctx, func() (*onepassword.Client, error) {
		return onepassword.NewClient(ctx, onepassword.WithServiceAccountToken(token), onepassword.WithIntegrationInfo("Agartha", "v1"))
	})
	if err != nil {
		return nil, fmt.Errorf("1Password refused the service account: %w", err)
	}
	return serviceAccount{client}, nil
}

// within stops waiting when the context ends, which the library may not notice.
func within[T any](ctx context.Context, call func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := call()
		done <- result{value, err}
	}()
	select {
	case <-ctx.Done():
		var none T
		return none, errors.New("the answer from 1Password took too long")
	case finished := <-done:
		return finished.value, finished.err
	}
}

// Verify has nothing left to do, because opening signs in.
func (s serviceAccount) Verify(context.Context) error { return nil }

func (s serviceAccount) Close(context.Context) {}

func (s serviceAccount) Read(ctx context.Context, reference string) (any, error) {
	if _, err := parseItemReference(reference); err != nil {
		return nil, err
	}
	value, err := within(ctx, func() (string, error) { return s.client.Secrets().Resolve(ctx, reference) })
	if err != nil {
		return nil, fmt.Errorf("1Password can't read %s: %w", reference, err)
	}
	return value, nil
}
