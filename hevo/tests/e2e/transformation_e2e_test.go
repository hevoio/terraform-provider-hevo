package e2e_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// transformationSpec is HEVO_E2E_TRANSFORMATION: a GitHub repository no project of the team links
// yet, a GitHub account (from hevo_git_accounts) that reaches it, a Destination, and the dbt command
// the job runs.
type transformationSpec struct {
	RepoURL       string `json:"repo_url"`
	AccountID     string `json:"account_id"`
	DestinationID string `json:"destination_id"`
	DbtCommand    string `json:"dbt_command"`
}

// TestTransformationE2E creates a project, environment, variables, job and job state, edits and
// pauses the job, imports every resource, and destroys them.
//
//nolint:paralleltest,funlen // creates Hevo resources; one flow, top to bottom
func TestTransformationE2E(t *testing.T) {
	raw := os.Getenv("HEVO_E2E_TRANSFORMATION")
	if raw == "" {
		t.Skip("set HEVO_E2E_TRANSFORMATION to run the Transformation acceptance test")
	}

	var spec transformationSpec
	if err := json.Unmarshal([]byte(raw), &spec); err != nil {
		t.Fatalf("HEVO_E2E_TRANSFORMATION: %v", err)
	}

	if spec.DbtCommand == "" {
		spec.DbtCommand = "dbt run"
	}

	suffix := time.Now().UnixNano()
	hcl := func(jobName, runAt string, paused bool) string {
		return fmt.Sprintf(`
resource "hevo_transformation_project" "test" {
  name         = "tf-acc-%[1]d"
  git_provider = "github"
  repo_url     = %[2]q
  account_id   = %[3]q
}

resource "hevo_transformation_environment" "test" {
  project_id     = hevo_transformation_project.test.id
  name           = "Prod"
  type           = "PRODUCTION"
  default_schema = "tf_acc_%[1]d"
  destination_id = %[4]q
}

resource "hevo_transformation_environment_variable" "test" {
  project_id            = hevo_transformation_project.test.id
  key                   = "DBT_TF_ACC"
  project_default_value = "dev"
  environment_values    = { (hevo_transformation_environment.test.id) = "prod" }
}

resource "hevo_transformation_environment_variable" "secret" {
  project_id         = hevo_transformation_project.test.id
  key                = "DBT_ENV_SECRET_TF_ACC"
  environment_values = { (hevo_transformation_environment.test.id) = "s3cret" }
}

resource "hevo_transformation_job" "test" {
  project_id           = hevo_transformation_project.test.id
  environment_id       = hevo_transformation_environment.test.id
  name                 = %[5]q
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = [%[6]q]
  run_source_freshness = false
  generate_docs_on_run = false
  schedule = {
    schedule_type = "TIME_OF_DAY"
    run_at        = %[7]q
    run_on_days   = ["MONDAY"]
  }
}

resource "hevo_transformation_job_state" "test" {
  job_id = hevo_transformation_job.test.id
  paused = %[8]t
}

data "hevo_transformation_jobs" "test" {
  project_id = hevo_transformation_project.test.id
  depends_on = [hevo_transformation_job_state.test]
}
`, suffix, spec.RepoURL, spec.AccountID, spec.DestinationID, jobName, spec.DbtCommand, runAt, paused)
	}

	importID := func(attrs ...string) resource.ImportStateIdFunc {
		return func(s *terraform.State) (string, error) {
			parts := make([]string, 0, len(attrs))

			for _, attr := range attrs {
				dot := strings.LastIndex(attr, ".")
				address, key := attr[:dot], attr[dot+1:]
				parts = append(parts, s.RootModule().Resources[address].Primary.Attributes[key])
			}

			return strings.Join(parts, ":"), nil
		}
	}

	resource.Test(t, resource.TestCase{
		PreCheck:                 func() { preCheck(t) },
		ProtoV6ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config: hcl("tf-acc-job", "03:15", false),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_job.test", "status", "ACTIVE"),
					resource.TestCheckResourceAttr("hevo_transformation_job.test", "dbt_commands.#", "1"),
					resource.TestCheckResourceAttr("data.hevo_transformation_jobs.test", "jobs.#", "1"),
				),
			},
			{
				Config: hcl("tf-acc-job-renamed", "04:45", true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_job.test", "name", "tf-acc-job-renamed"),
					resource.TestCheckResourceAttr("hevo_transformation_job_state.test", "paused", "true"),
					resource.TestCheckResourceAttr("data.hevo_transformation_jobs.test", "jobs.0.status", "DISABLED"),
				),
			},
			{ResourceName: "hevo_transformation_project.test", ImportState: true, ImportStateVerify: true},
			{
				ResourceName:      "hevo_transformation_environment.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: importID("hevo_transformation_environment.test.project_id", "hevo_transformation_environment.test.id"),
			},
			{
				ResourceName:      "hevo_transformation_environment_variable.test",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: importID("hevo_transformation_environment_variable.test.id"),
			},
			{
				ResourceName:      "hevo_transformation_job.test",
				ImportState:       true,
				ImportStateVerify: true,
				// job_state paused the job after the job resource last read it.
				ImportStateVerifyIgnore: []string{"timeouts", "status", "status_reason"},
			},
			{
				ResourceName:            "hevo_transformation_job_state.test",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateIdFunc:       importID("hevo_transformation_job_state.test.job_id"),
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
		},
	})
}
