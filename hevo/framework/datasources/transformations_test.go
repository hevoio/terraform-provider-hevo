package datasources_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	sdkmock "github.com/hevoio/hevo-go-sdk/tests/mock"

	"github.com/hevoio/terraform-provider-hevo/hevo/tests/mock"
)

const (
	transformationProjectJSON = `{"id": 3, "name": "Analytics", "repo_url": "https://github.com/acme/dbt", "repo_name": "dbt",
  "git_provider": "github", "git_account_id": 11, "created_at": 1760000000000, "created_by": 501}`
	transformationEnvironmentJSON = `{"id": 2, "name": "Prod", "type": "PRODUCTION", "use_custom_branch": false,
  "default_schema": "analytics", "destination_id": 7, "created_at": 1760000000000, "created_by": 501}`
	transformationJobJSON = `{"id": 9, "job_name": "Nightly", "job_type": "DEPLOY", "status": "ACTIVE", "project_id": 3,
  "environment_id": 2, "trigger": "SCHEDULED", "run_source_freshness": false, "generate_docs_on_run": true,
  "schedule": {"schedule_type": "FIXED_INTERVAL", "interval_hours": 6}, "dbt_commands": ["dbt deps", "dbt build"],
  "created_at": 1760000000000, "created_by": 501}`
)

func TestTransformationDatasourcesMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	client.When(http.MethodGet, "/api/v2/transformer/git-accounts").ThenReply(http.StatusOK,
		`{"code": "Success", "has_more": false, "data": [{"id": 11, "name": "acme", "account_type": "ORGANIZATION", "git_provider": "github"}]}`)
	client.When(http.MethodGet, "/api/v2/transformer/projects/3").ThenReply(http.StatusOK,
		`{"code": "Success", "data": `+transformationProjectJSON+`}`)
	client.When(http.MethodGet, "/api/v2/transformer/projects").ThenCall(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("limit") != "500" {
			t.Errorf("limit = %q, want the same page size on every page", req.URL.Query().Get("limit"))
		}

		if req.URL.Query().Get("cursor") == "" {
			return sdkmock.NewResponse(req, http.StatusOK,
				`{"code": "Success", "has_more": true, "next_cursor": "p2", "data": [`+transformationProjectJSON+`]}`), nil
		}

		return sdkmock.NewResponse(req, http.StatusOK, `{"code": "Success", "has_more": false, "data": [
			{"id": 4, "name": "Marketing", "git_provider": "git_clone", "repo_url": "git@bitbucket.org:acme/m.git",
			 "git_account_id": 203, "project_subdirectory": "dbt"}]}`), nil
	})
	client.When(http.MethodGet, "/api/v2/transformer/projects/3/environments/2").ThenReply(http.StatusOK,
		`{"code": "Success", "data": `+transformationEnvironmentJSON+`}`)
	client.When(http.MethodGet, "/api/v2/transformer/projects/3/environments").ThenReply(http.StatusOK,
		`{"code": "Success", "has_more": false, "data": [`+transformationEnvironmentJSON+`]}`)
	client.When(http.MethodGet, "/api/v2/transformer/projects/3/environments/variables").ThenReply(http.StatusOK,
		`{"code": "Success", "data": {"environments": [{"environment_id": 2, "environment_name": "Prod"}],
		  "variables": [{"key": "DBT_TARGET", "project_default_value": "dev", "environment_values": [{"environment_id": 2, "value": "prod"}]},
		                {"key": "DBT_ENV_SECRET_TOKEN", "environment_values": [{"environment_id": 2, "value": "**********"}]}]}}`)
	client.When(http.MethodGet, "/api/v2/transformer/projects/3/environments/variables/DBT_TARGET").ThenReply(http.StatusOK,
		`{"code": "Success", "data": {"key": "DBT_TARGET", "project_default_value": "dev"}}`)
	client.When(http.MethodGet, "/api/v2/transformer/jobs/9").ThenReply(http.StatusOK,
		`{"code": "Success", "data": `+transformationJobJSON+`}`)
	client.When(http.MethodGet, "/api/v2/transformer/jobs/projects/3").ThenCall(func(req *http.Request) (*http.Response, error) {
		if q := req.URL.Query(); q.Get("job_type") != "DEPLOY" || q.Get("status") != "ACTIVE" {
			t.Errorf("filters = %v", q)
		}

		return sdkmock.NewResponse(req, http.StatusOK, `{"code": "Success", "has_more": false, "data": [{"id": 9,
			"job_name": "Nightly", "job_type": "DEPLOY", "status": "ACTIVE", "project_id": 3, "environment_id": 2,
			"trigger": "SCHEDULED", "last_run_at": 1760000000000, "last_run_status": "COMPLETED",
			"created_at": 1760000000000, "created_by": 501}]}`), nil
	})
	client.When(http.MethodGet, "/api/v2/transformer/jobs/9/run-history").ThenCall(func(req *http.Request) (*http.Response, error) {
		if req.URL.Query().Get("limit") != "3" {
			t.Errorf("limit = %q, want 3 on every page", req.URL.Query().Get("limit"))
		}

		run := `{"id": "r-%s", "trigger": "SCHEDULED", "status": "COMPLETED", "git_details": {"source_branch": "main",
			"commit_id": "abc"}, "created_at": 1760000000000, "ended_at": 1760000100000}`
		if req.URL.Query().Get("cursor") == "" {
			return sdkmock.NewResponse(req, http.StatusOK, `{"code": "Success", "has_more": true, "next_cursor": "c2", "data": [`+
				fmt.Sprintf(run, "1")+`,`+fmt.Sprintf(run, "2")+`]}`), nil
		}

		return sdkmock.NewResponse(req, http.StatusOK, `{"code": "Success", "has_more": true, "next_cursor": "c3", "data": [`+
			fmt.Sprintf(run, "3")+`,`+fmt.Sprintf(run, "4")+`]}`), nil
	})

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: mock.ProviderConfig + `
data "hevo_git_accounts" "all" {}
data "hevo_transformation_project" "p" { id = "3" }
data "hevo_transformation_projects" "all" {}
data "hevo_transformation_environment" "e" {
  project_id = "3"
  id         = "2"
}
data "hevo_transformation_environments" "all" { project_id = "3" }
data "hevo_transformation_environment_variables" "all" { project_id = "3" }
data "hevo_transformation_environment_variable" "target" {
  project_id = "3"
  key        = "DBT_TARGET"
}
data "hevo_transformation_job" "j" { id = "9" }
data "hevo_transformation_jobs" "active" {
  project_id = "3"
  job_types  = ["DEPLOY"]
  statuses   = ["ACTIVE"]
}
data "hevo_transformation_job_runs" "recent" {
  job_id = "9"
  limit  = 3
}
`,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.hevo_git_accounts.all", "accounts.0.id", "11"),
				resource.TestCheckResourceAttr("data.hevo_transformation_project.p", "account_id", "11"),
				resource.TestCheckResourceAttr("data.hevo_transformation_projects.all", "projects.#", "2"),
				resource.TestCheckResourceAttr("data.hevo_transformation_projects.all", "projects.1.project_subdirectory", "dbt"),
				resource.TestCheckResourceAttr("data.hevo_transformation_environment.e", "destination_id", "7"),
				resource.TestCheckResourceAttr("data.hevo_transformation_environments.all", "environments.0.name", "Prod"),
				resource.TestCheckResourceAttr("data.hevo_transformation_environment_variables.all", "variables.#", "2"),
				resource.TestCheckResourceAttr("data.hevo_transformation_environment_variables.all",
					"variables.1.environment_values.2", "**********"),
				resource.TestCheckResourceAttr("data.hevo_transformation_environment_variable.target", "project_default_value", "dev"),
				resource.TestCheckResourceAttr("data.hevo_transformation_job.j", "dbt_commands.#", "1"),
				resource.TestCheckResourceAttr("data.hevo_transformation_job.j", "schedule.interval_hours", "6"),
				resource.TestCheckResourceAttr("data.hevo_transformation_jobs.active", "jobs.0.last_run_status", "COMPLETED"),
				resource.TestCheckResourceAttr("data.hevo_transformation_jobs.active", "jobs.0.last_run_at", "2025-10-09T08:53:20Z"),
				resource.TestCheckResourceAttr("data.hevo_transformation_job_runs.recent", "runs.#", "3"),
				resource.TestCheckResourceAttr("data.hevo_transformation_job_runs.recent", "runs.2.id", "r-3"),
				resource.TestCheckResourceAttr("data.hevo_transformation_job_runs.recent", "runs.0.commit_id", "abc"),
			),
		}},
	})
}
