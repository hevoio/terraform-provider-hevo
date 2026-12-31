package core

import (
	"errors"
	"net/http"
	"regexp"
	"strings"

	httputils "github.com/hevoio/hevo-go-sdk/http_utils"
)

// SchemaReadErrorDetail is the text of a failure to read a connector's schema at plan time. It
// suggests planning without the schema, except for a 401, which fails every call.
func SchemaReadErrorDetail(err error) string {
	if isUnauthorized(err) {
		return ErrorDetail(err)
	}

	return strings.TrimSuffix(err.Error(), ".") + ". Set skip_plan_time_validation = true in the provider block " +
		"to plan without it; config mistakes then surface at apply."
}

func isUnauthorized(err error) bool {
	respErr, ok := errors.AsType[*httputils.ResponseError](err)

	return ok && respErr.StatusCode == http.StatusUnauthorized
}

// apiPhrases rewrites the API calls that Hevo's messages suggest into their Terraform equivalents.
var apiPhrases = []struct {
	pattern     *regexp.Regexp
	replacement string
}{
	{regexp.MustCompile(`POST (?:/api/v2/transformer)?/git-ssh-keys\b`), "a `hevo_git_ssh_key` resource"},
	{regexp.MustCompile(`GET (?:/api/v2/transformer)?/git-accounts\b`), "the `hevo_git_accounts` data source"},
	{
		regexp.MustCompile(`To get its public_key, send a GET request to (?:/api/v2/transformer)?/git-ssh-keys/\{account_id\}\.`),
		"Its public_key is on the project's `hevo_git_ssh_key` resource.",
	},
	{
		regexp.MustCompile(`GET (?:/api/v2/transformer)?/git-ssh-keys/\{id\}, with the project's account_id as id, returns its public_key\.`),
		"its public_key is on the project's `hevo_git_ssh_key` resource.",
	},
	{regexp.MustCompile(` (?:To change its values, send a PUT request to \S+|Use PUT to change its values)\.`), ""},
}

// ErrorDetail is the text of an error for a diagnostic: the API's own message, with the API calls
// it suggests named as their Terraform equivalents. A 401 also says which host the keys were sent
// to, since keys of a team on another Hevo host get the same answer as wrong keys.
func ErrorDetail(err error) string {
	if isUnauthorized(err) {
		return err.Error() + "\n\nCheck that access_key and secret_key belong to a team on the host the provider " +
			"uses: host in the provider block, else the " + "HEVO_HOST environment variable, else https://us.hevodata.com."
	}

	detail := err.Error()
	for _, phrase := range apiPhrases {
		detail = phrase.pattern.ReplaceAllLiteralString(detail, phrase.replacement)
	}

	return detail
}
