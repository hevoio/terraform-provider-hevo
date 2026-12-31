package core

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	httputils "github.com/hevoio/hevo-go-sdk/http_utils"
)

func TestErrorDetail(t *testing.T) {
	t.Parallel()

	unauthorized := &httputils.ResponseError{StatusCode: http.StatusUnauthorized}
	if got := ErrorDetail(unauthorized); !strings.HasPrefix(got, "hevo: 401: Unauthorized\n\n") || !strings.Contains(got, "HEVO_HOST") {
		t.Errorf("ErrorDetail(401) = %q, want the API's error and the host hint", got)
	}

	for _, err := range []error{
		&httputils.ResponseError{StatusCode: http.StatusBadRequest, Code: "INVALID_INPUT", Message: "Bad."},
		errors.New("context deadline exceeded"),
	} {
		if got := ErrorDetail(err); got != err.Error() {
			t.Errorf("ErrorDetail(%v) = %q, want the error as is", err, got)
		}
	}
}

func TestErrorDetailNamesTerraformEquivalents(t *testing.T) {
	t.Parallel()

	tests := []struct {
		message  string
		expected string
	}{
		{
			"SSH key 7 is already linked to another Transformation project. Create a new key with POST " +
				"/api/v2/transformer/git-ssh-keys for this Transformation project.",
			"SSH key 7 is already linked to another Transformation project. Create a new key with a " +
				"`hevo_git_ssh_key` resource for this Transformation project.",
		},
		{
			"account_id 7 is not an SSH key in your team. Create a key with POST /api/v2/transformer/git-ssh-keys, and use its ID.",
			"account_id 7 is not an SSH key in your team. Create a key with a `hevo_git_ssh_key` resource, and use its ID.",
		},
		{
			"SSH key 7 is already used by another project. Create a new key with POST /git-ssh-keys for this project.",
			"SSH key 7 is already used by another project. Create a new key with a `hevo_git_ssh_key` resource for this project.",
		},
		{
			"account_id 7 is not a GitHub account connected to your team. Use an ID returned by GET /api/v2/transformer/git-accounts.",
			"account_id 7 is not a GitHub account connected to your team. Use an ID returned by the `hevo_git_accounts` data source.",
		},
		{
			"The Git host did not accept the SSH key of this Transformation project. Add the key to your repository again as " +
				"a read-only SSH key. To get its public_key, send a GET request to /api/v2/transformer/git-ssh-keys/{account_id}.",
			"The Git host did not accept the SSH key of this Transformation project. Add the key to your repository again as " +
				"a read-only SSH key. Its public_key is on the project's `hevo_git_ssh_key` resource.",
		},
		{
			"the Git host rejected the project's SSH key. Add the key back to the repository as a read-only access key; " +
				"GET /git-ssh-keys/{id}, with the project's account_id as id, returns its public_key.",
			"the Git host rejected the project's SSH key. Add the key back to the repository as a read-only access key; " +
				"its public_key is on the project's `hevo_git_ssh_key` resource.",
		},
		{
			"A variable named 'DBT_X' already exists in this project. To change its values, send a PUT request to " +
				"/api/v2/transformer/projects/12/environments/variables/DBT_X.",
			"A variable named 'DBT_X' already exists in this project.",
		},
		{
			"A variable named DBT_X already exists in this project. Use PUT to change its values.",
			"A variable named DBT_X already exists in this project.",
		},
	}
	for _, tt := range tests {
		t.Run(tt.expected, func(t *testing.T) {
			t.Parallel()

			err := &httputils.ResponseError{StatusCode: http.StatusBadRequest, Code: "INVALID_INPUT", Message: tt.message}
			if got, want := ErrorDetail(err), "hevo: 400 INVALID_INPUT: "+tt.expected; got != want {
				t.Errorf("ErrorDetail() = %q, want %q", got, want)
			}
		})
	}
}

func TestSchemaReadErrorDetail(t *testing.T) {
	t.Parallel()

	notFound := &httputils.ResponseError{StatusCode: http.StatusNotFound, Code: "RESOURCE_NOT_FOUND", Message: "No connector `x`."}
	if got := SchemaReadErrorDetail(notFound); !strings.Contains(got, "`x`. Set skip_plan_time_validation") {
		t.Errorf("SchemaReadErrorDetail(404) = %q, want one period before the hint", got)
	}

	if got := SchemaReadErrorDetail(&httputils.ResponseError{StatusCode: http.StatusUnauthorized}); strings.Contains(got, "skip_plan_time_validation") {
		t.Errorf("SchemaReadErrorDetail(401) = %q, want no hint to skip validation", got)
	}
}
