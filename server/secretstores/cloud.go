package secretstores

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	model "github.com/PaulChristophel/agartha/server/model/agartha"
)

var (
	awsRegion   = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-\d{1,2}$`)
	awsKeyID    = regexp.MustCompile(`^[A-Z0-9]{16,128}$`)
	azureID     = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	azureSecret = regexp.MustCompile(`^[0-9A-Za-z-]{1,127}$`)
	azureVer    = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// azureClouds tell which sign-in goes with the hosts of a vault.
var azureClouds = map[string]string{
	".vault.azure.net":         "login.microsoftonline.com",
	".vault.azure.cn":          "login.chinacloudapi.cn",
	".vault.usgovcloudapi.net": "login.microsoftonline.us",
	".vault.microsoftazure.de": "login.microsoftonline.de",
}

// splitKey splits name#key, where the key picks a value from a secret written as JSON.
func splitKey(reference string) (string, string) {
	name, key, _ := strings.Cut(reference, "#")
	return name, key
}

// pick returns a secret, or one value of it if it is JSON.
func pick(name, text, key string) (any, error) {
	if key == "" {
		return text, nil
	}
	var values map[string]any
	if err := json.Unmarshal([]byte(text), &values); err != nil {
		return nil, fmt.Errorf("%s is no JSON object, so #%s can't be read from it", name, key)
	}
	value, ok := values[key]
	if !ok {
		return nil, fmt.Errorf("%s has no key %q", name, key)
	}
	return value, nil
}

func parseAWSReference(reference string) (string, string, error) {
	name, key := splitKey(reference)
	if name == "" || len(name) > 2048 || strings.ContainsFunc(reference, control) || strings.Contains(key, "#") {
		return "", "", errors.New("write a reference to AWS Secrets Manager as the name or ARN of the secret, with #key for a value in JSON, such as web/db#password")
	}
	return name, key, nil
}

func parseAzureReference(reference string) (string, string, string, error) {
	path, key := splitKey(reference)
	name, version, _ := strings.Cut(path, "/")
	if !azureSecret.MatchString(name) || (version != "" && !azureVer.MatchString(version)) || strings.ContainsFunc(key, control) || strings.Contains(key, "#") {
		return "", "", "", errors.New("write a reference to Azure Key Vault as the name of the secret, optionally with /version, and #key for a value in JSON, such as web-db#password")
	}
	return name, version, key, nil
}

// checkCloud normalizes the settings of AWS and Azure.
func checkCloud(kind string, settings Settings, clean Settings) (Settings, string) {
	switch kind {
	case model.CredentialAWSSecrets:
		clean.Region, clean.AccessKeyID = strings.TrimSpace(settings.Region), strings.TrimSpace(settings.AccessKeyID)
		if !awsRegion.MatchString(clean.Region) {
			return clean, "A region such as eu-central-1 is required."
		}
		if !awsKeyID.MatchString(clean.AccessKeyID) {
			return clean, "The access key ID is not valid."
		}
	case model.CredentialAzureKeyVault:
		clean.TenantID, clean.ClientID = strings.TrimSpace(settings.TenantID), strings.TrimSpace(settings.ClientID)
		if clean.Address == "" {
			return clean, "The address of the vault is required, such as https://team.vault.azure.net."
		}
		address, _ := url.Parse(clean.Address)
		if azureLogin(address.Hostname()) == "" {
			return clean, "The address is not that of an Azure key vault, such as https://team.vault.azure.net."
		}
		if address.Path != "" {
			return clean, "The address of the vault is its host alone, such as https://team.vault.azure.net."
		}
		if !azureID.MatchString(clean.TenantID) || !azureID.MatchString(clean.ClientID) {
			return clean, "The tenant ID and the client ID of the service principal are required."
		}
	}
	return clean, ""
}

func azureLogin(host string) string {
	for suffix, login := range azureClouds {
		if strings.HasSuffix(strings.ToLower(host), suffix) {
			return login
		}
	}
	return ""
}

// awsStore reads AWS Secrets Manager.
type awsStore struct {
	client                   *http.Client
	address                  *url.URL
	region, keyID, secretKey string
	read                     map[string]string
}

func (c *Client) openAWS(settings Settings, secret string) (Store, error) {
	endpoint := settings.Address
	if endpoint == "" {
		endpoint = "https://secretsmanager." + settings.Region + ".amazonaws.com"
	}
	address, err := url.Parse(endpoint)
	if err != nil || address.Scheme != "https" || address.Host == "" {
		return nil, errors.New("the address must start with https://")
	}
	if err := c.check(address.Host); err != nil {
		return nil, err
	}
	return &awsStore{client: c.http, address: address, region: settings.Region, keyID: settings.AccessKeyID, secretKey: secret, read: map[string]string{}}, nil
}

// awsError is an answer of AWS other than success.
type awsError struct {
	code    int
	kind    string
	message string
}

func (e awsError) Error() string {
	if e.message != "" {
		return "AWS answered " + e.kind + ": " + strings.TrimSuffix(e.message, ".")
	}
	return fmt.Sprintf("AWS answered with status %d %s", e.code, e.kind)
}

func (a *awsStore) getSecret(ctx context.Context, id string) (string, error) {
	body, _ := json.Marshal(map[string]string{"SecretId": id})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.address.String()+"/", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("the address is not valid")
	}
	request.Header.Set("Content-Type", "application/x-amz-json-1.1")
	request.Header.Set("X-Amz-Target", "secretsmanager.GetSecretValue")
	signV4(request, body, a.keyID, a.secretKey, a.region, "secretsmanager", time.Now())
	response, err := a.client.Do(request)
	if err != nil {
		return "", reachError(a.address.Host, err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return "", reachError(a.address.Host, err)
	}
	var answer struct {
		Type         string `json:"__type"`
		Message      string `json:"message"`
		Message2     string `json:"Message"`
		SecretString *string
	}
	_ = json.Unmarshal(content, &answer)
	if response.StatusCode/100 != 2 {
		kind := answer.Type[strings.LastIndex(answer.Type, "#")+1:]
		return "", awsError{response.StatusCode, kind, answer.Message + answer.Message2}
	}
	if answer.SecretString == nil {
		return "", fmt.Errorf("%s holds binary data, which Agartha can't use", id)
	}
	return *answer.SecretString, nil
}

func (a *awsStore) Verify(ctx context.Context) error {
	// A secret that doesn't exist: AWS tells that, or that it may not be read, only after checking the key.
	_, err := a.getSecret(ctx, "agartha-verify-"+fmt.Sprint(time.Now().UnixNano()))
	if failed, ok := errors.AsType[awsError](err); ok && (failed.kind == "ResourceNotFoundException" || failed.kind == "AccessDeniedException") {
		return nil
	}
	if err == nil {
		return nil
	}
	return a.explain(err)
}

func (a *awsStore) explain(err error) error {
	if failed, ok := errors.AsType[awsError](err); ok {
		switch failed.kind {
		case "UnrecognizedClientException", "InvalidSignatureException", "IncompleteSignature", "SignatureDoesNotMatch":
			return errors.New("AWS refused the access key")
		case "AccessDeniedException":
			return errors.New("the access key may not read this secret")
		case "ResourceNotFoundException":
			return errors.New("there is no such secret")
		}
	}
	return err
}

func (a *awsStore) Close(context.Context) {}

func (a *awsStore) Read(ctx context.Context, reference string) (any, error) {
	name, key, err := parseAWSReference(reference)
	if err != nil {
		return nil, err
	}
	text, found := a.read[name]
	if !found {
		if text, err = a.getSecret(ctx, name); err != nil {
			return nil, fmt.Errorf("%s: %w", name, a.explain(err))
		}
		a.read[name] = text
	}
	return pick(name, text, key)
}

func reachError(host string, err error) error {
	if failed, ok := errors.AsType[*url.Error](err); ok {
		if failed.Timeout() {
			return fmt.Errorf("the answer from %s took too long", host)
		}
		err = failed.Err
	}
	return fmt.Errorf("can't reach %s: %w", host, err)
}

// azureStore reads Azure Key Vault as a service principal.
type azureStore struct {
	api
	read map[string]string
}

func (c *Client) openAzure(ctx context.Context, settings Settings, secret string) (Store, error) {
	address, err := url.Parse(settings.Address)
	if err != nil || address.Scheme != "https" || address.Host == "" {
		return nil, errors.New("the address must start with https://")
	}
	login := azureLogin(address.Hostname())
	if login == "" {
		return nil, errors.New("the address is not that of an Azure key vault")
	}
	for _, host := range []string{address.Host, login} {
		if err := c.check(host); err != nil {
			return nil, err
		}
	}
	scope := "https://" + strings.TrimPrefix(address.Hostname()[strings.Index(address.Hostname(), "."):], ".") + "/.default"
	form := url.Values{"grant_type": {"client_credentials"}, "client_id": {settings.ClientID}, "client_secret": {secret}, "scope": {scope}}
	tokenURL := "https://" + login + "/" + url.PathEscape(settings.TenantID) + "/oauth2/v2.0/token"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, reachError(login, err)
	}
	defer func() { _ = response.Body.Close() }()
	var answer struct {
		Token       string `json:"access_token"`
		Description string `json:"error_description"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, maxAnswer)).Decode(&answer)
	if response.StatusCode/100 != 2 || answer.Token == "" {
		// The first line names the problem; the rest are trace IDs.
		reason, _, _ := strings.Cut(answer.Description, "\r\n")
		if reason == "" {
			reason = fmt.Sprintf("status %d", response.StatusCode)
		}
		return nil, fmt.Errorf("Azure refused the service principal: %s", strings.TrimSuffix(reason, "."))
	}
	store := &azureStore{client: c.http, address: address, header: http.Header{}, read: map[string]string{}}
	store.header.Set("Authorization", "Bearer "+answer.Token)
	return store, nil
}

var azureQuery = url.Values{"api-version": {"7.4"}}

func (a *azureStore) explain(err error) error {
	switch {
	case answered(err, http.StatusUnauthorized):
		return fmt.Errorf("the vault on %s refused the sign-in", a.address.Host)
	case answered(err, http.StatusForbidden):
		return fmt.Errorf("the service principal may not read secrets in the vault on %s", a.address.Host)
	case answered(err, http.StatusNotFound):
		return errors.New("there is no such secret")
	}
	return err
}

// Verify reads a secret that doesn't exist: the vault answers 404 only to those who may read secrets.
func (a *azureStore) Verify(ctx context.Context) error {
	err := a.call(ctx, http.MethodGet, []string{"secrets", "agartha-verify"}, azureQuery, nil, nil)
	if err == nil || answered(err, http.StatusNotFound) {
		return nil
	}
	return a.explain(err)
}

func (a *azureStore) Close(context.Context) {}

func (a *azureStore) Read(ctx context.Context, reference string) (any, error) {
	name, version, key, err := parseAzureReference(reference)
	if err != nil {
		return nil, err
	}
	path := []string{"secrets", name}
	if version != "" {
		path = append(path, version)
	}
	cached := strings.Join(path, "/")
	text, found := a.read[cached]
	if !found {
		var answer struct {
			Value string `json:"value"`
		}
		if err := a.call(ctx, http.MethodGet, path, azureQuery, nil, &answer); err != nil {
			return nil, fmt.Errorf("%s: %w", name, a.explain(err))
		}
		text = answer.Value
		a.read[cached] = text
	}
	return pick(name, text, key)
}
