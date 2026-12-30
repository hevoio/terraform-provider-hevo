package resources_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	sdkmock "github.com/hevoio/hevo-go-sdk/tests/mock"

	"github.com/hevoio/terraform-provider-hevo/hevo/tests/mock"
)

const jobPath = "/api/v2/transformer/jobs/9"

// fakeJob is job 9 of project 3. Writes and actions pass through a transitional status for one
// read; the first update answers 409. Details list "dbt deps" first, like Hevo.
type fakeJob struct {
	mu          sync.Mutex
	exists      bool
	job         map[string]any
	status      string
	transition  string
	reason      string
	failCreate  bool
	conflictOne bool
	writes      []map[string]any
	enables     int
	disables    int
	deleteReads int
}

func (f *fakeJob) data() map[string]any {
	data := map[string]any{"id": 9, "project_id": 3, "created_at": 1760000000000, "created_by": 501}
	maps.Copy(data, f.job)

	if commands, ok := f.job["dbt_commands"].([]any); ok {
		data["dbt_commands"] = append([]any{"dbt deps"}, commands...)
	}

	data["status"] = f.status
	if f.transition != "" {
		data["status"], f.transition = f.transition, ""
	}

	if f.reason != "" {
		data["status_reason"] = f.reason
	}

	return data
}

func (f *fakeJob) reply(req *http.Request, status int) *http.Response {
	body, _ := json.Marshal(map[string]any{"code": "Success", "data": f.data()})

	return sdkmock.NewResponse(req, status, string(body))
}

func (f *fakeJob) write(req *http.Request) {
	body := map[string]any{}
	_ = json.NewDecoder(req.Body).Decode(&body)
	delete(body, "project_id")

	f.writes = append(f.writes, body)
	f.job, f.exists = body, true
}

func (f *fakeJob) register(client *sdkmock.HTTPClient) {
	client.When(http.MethodPost, "/api/v2/transformer/jobs").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.write(req)

		f.status, f.transition = "ACTIVE", "INITIALIZING"
		if f.failCreate {
			f.status, f.reason = "FAILED", "The GitHub webhook couldn't be created."
		}

		return f.reply(req, http.StatusAccepted), nil
	})

	client.When(http.MethodPut, jobPath).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		if f.conflictOne {
			f.conflictOne = false

			return sdkmock.NewResponse(req, http.StatusConflict, `{"code": "RESOURCE_CONFLICT", "message": "busy"}`), nil
		}

		f.write(req)

		if f.status == "ACTIVE" {
			f.transition = "INITIALIZING"
		}

		return f.reply(req, http.StatusOK), nil
	})

	client.When(http.MethodGet, jobPath).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		if !f.exists {
			return sdkmock.NewResponse(req, http.StatusNotFound, `{"code": "RESOURCE_NOT_FOUND", "message": "gone"}`), nil
		}

		if f.status == "DELETING" {
			if f.deleteReads++; f.deleteReads > 1 {
				f.exists = false
			}
		}

		return f.reply(req, http.StatusOK), nil
	})

	client.When(http.MethodDelete, jobPath).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.status = "DELETING"

		return f.reply(req, http.StatusAccepted), nil
	})

	client.When(http.MethodPost, jobPath+"/enable").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.enables++
		f.status, f.transition, f.reason = "ACTIVE", "ENABLING", ""

		return f.reply(req, http.StatusAccepted), nil
	})

	client.When(http.MethodPost, jobPath+"/disable").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.disables++
		f.status, f.transition = "DISABLED", "DISABLING"

		return f.reply(req, http.StatusAccepted), nil
	})
}

func (f *fakeJob) lastWrite() string {
	f.mu.Lock()
	defer f.mu.Unlock()

	body, _ := json.Marshal(f.writes[len(f.writes)-1])

	return string(body)
}

func (f *fakeJob) setStatus(status string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.status = status
}

func jobConfig(body string) string {
	return mock.ProviderConfig + `
resource "hevo_transformation_job" "j" {
  project_id     = "3"
  environment_id = "2"
  name           = "Nightly build"
` + body + `
}
`
}

const scheduledJob = `
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = true
  schedule = {
    schedule_type = "TIME_OF_DAY"
    run_at        = "02:30"
    run_on_days   = ["MONDAY", "FRIDAY"]
  }
`

const afterSyncJob = `
  job_type             = "DEPLOY"
  trigger              = "ON_PIPELINE_SYNC"
  integration_ids      = ["42"]
  dbt_commands         = ["dbt run", "dbt test"]
  run_source_freshness = true
  generate_docs_on_run = false
`

func TestTransformationJobResourceMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeJob{conflictOne: true}
	fake.register(client)

	expectWrite := func(want string) func(*terraformState) error {
		return func(*terraformState) error {
			if got := fake.lastWrite(); got != want {
				return fmt.Errorf("body = %s, want %s", got, want)
			}

			return nil
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				// Hevo lists "dbt deps" first; the plan after apply is still empty.
				Config: jobConfig(scheduledJob),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_job.j", "id", "9"),
					resource.TestCheckResourceAttr("hevo_transformation_job.j", "status", "ACTIVE"),
					resource.TestCheckResourceAttr("hevo_transformation_job.j", "dbt_commands.#", "1"),
					resource.TestCheckResourceAttr("hevo_transformation_job.j", "dbt_commands.0", "dbt build"),
					resource.TestCheckResourceAttr("hevo_transformation_job.j", "schedule.run_on_days.#", "2"),
					expectWrite(`{"dbt_commands":["dbt build"],"environment_id":2,"generate_docs_on_run":true,`+
						`"job_name":"Nightly build","job_type":"DEPLOY","run_source_freshness":false,`+
						`"schedule":{"run_at":"02:30","run_on_days":["FRIDAY","MONDAY"],"schedule_type":"TIME_OF_DAY"},`+
						`"trigger":"SCHEDULED"}`),
				),
			},
			{
				// The first update answers 409 and is retried; the whole job is sent, so schedule is cleared.
				Config: jobConfig(afterSyncJob),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_job.j", "trigger", "ON_PIPELINE_SYNC"),
					resource.TestCheckNoResourceAttr("hevo_transformation_job.j", "schedule"),
					expectWrite(`{"dbt_commands":["dbt run","dbt test"],"environment_id":2,"generate_docs_on_run":false,`+
						`"integration_ids":[42],"job_name":"Nightly build","job_type":"DEPLOY","run_source_freshness":true,`+
						`"trigger":"ON_PIPELINE_SYNC"}`),
				),
			},
			{
				// Disabled in the Hevo UI: status changes, the settings don't, so nothing to apply.
				PreConfig: func() { fake.setStatus("DISABLED") },
				Config:    jobConfig(afterSyncJob),
				PlanOnly:  true,
			},
			{
				ResourceName:            "hevo_transformation_job.j",
				ImportState:             true,
				ImportStateId:           "9",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts", "status"},
			},
		},
		CheckDestroy: func(*terraformState) error {
			if fake.exists {
				return errors.New("job still exists after destroy")
			}

			return nil
		},
	})
}

func TestTransformationJobFailedCreateIsTaintedMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeJob{failCreate: true}
	fake.register(client)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config:      jobConfig(scheduledJob),
				ExpectError: regexp.MustCompile(`The GitHub webhook couldn't be created`),
			},
			{
				// The job was recorded, tainted, so the next apply replaces it rather than orphaning it.
				Config:             jobConfig(scheduledJob),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
		},
	})
}

func TestTransformationJobValidateConfig(t *testing.T) {
	t.Parallel()

	_, factories := mock.NewProvider()

	cases := map[string]string{
		`Hevo runs dbt deps before the job's commands`: `
  job_type             = "DEPLOY"
  trigger              = "ON_DEMAND"
  dbt_commands         = ["dbt deps", "dbt run"]
  run_source_freshness = false
  generate_docs_on_run = false`,
		`A CI job takes trigger ON_PULL_REQUEST, ON_DEMAND`: `
  job_type     = "CI"
  trigger      = "SCHEDULED"
  dbt_commands = ["dbt build"]
  schedule     = { schedule_type = "CRON", cron_expression = "0 * * * *" }`,
		`Set schedule for a SCHEDULED job`: `
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = false`,
		`Set integration_ids to the Pipeline`: `
  job_type             = "DEPLOY"
  trigger              = "ON_PIPELINE_SYNC"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = false`,
		`DEPLOY jobs require run_source_freshness`: `
  job_type             = "DEPLOY"
  trigger              = "ON_DEMAND"
  dbt_commands         = ["dbt build"]
  generate_docs_on_run = false`,
		`generate_docs_on_run is used only by DEPLOY jobs`: `
  job_type             = "MERGE"
  trigger              = "ON_MERGE"
  dbt_commands         = ["dbt build"]
  generate_docs_on_run = false`,
		`DEPLOY jobs don't defer`: `
  job_type                = "DEPLOY"
  trigger                 = "ON_DEMAND"
  dbt_commands            = ["dbt build"]
  run_source_freshness    = false
  generate_docs_on_run    = false
  deferral_environment_id = "1"`,
		`interval_hours is used only by a FIXED_INTERVAL schedule`: `
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = false
  schedule             = { schedule_type = "TIME_OF_DAY", run_at = "01:00", interval_hours = 2 }`,
		`Put the days in cron_expression instead`: `
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = false
  schedule             = { schedule_type = "CRON", cron_expression = "0 * * * *", run_on_days = ["MONDAY"] }`,
		`"dbt compute" isn't a command Hevo runs`: `
  job_type             = "DEPLOY"
  trigger              = "ON_DEMAND"
  dbt_commands         = ["dbt compute"]
  run_source_freshness = false
  generate_docs_on_run = false`,
		`runs more often than every 5 minutes`: `
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = false
  schedule             = { schedule_type = "CRON", cron_expression = "*/2 * * * *" }`,
		`cron_expression must have five fields`: `
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = false
  schedule             = { schedule_type = "CRON", cron_expression = "hello" }`,
		`deferral_environment_id must be a numeric id, such as 42; got "dev"`: `
  job_type                = "CI"
  trigger                 = "ON_DEMAND"
  dbt_commands            = ["dbt build"]
  deferral_environment_id = "dev"`,
		`integration_ids[0] must be a numeric id`: `
  job_type             = "DEPLOY"
  trigger              = "ON_PIPELINE_SYNC"
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = false
  integration_ids      = ["orders"]`,
	}

	steps := make([]resource.TestStep, 0, len(cases))
	for message, body := range cases {
		steps = append(steps, resource.TestStep{
			Config:      jobConfig(body),
			PlanOnly:    true,
			ExpectError: regexp.MustCompile(regexp.QuoteMeta(message)),
		})
	}

	resource.UnitTest(t, resource.TestCase{ProtoV6ProviderFactories: factories, Steps: steps})
}

func jobStateConfig(paused bool) string {
	return mock.ProviderConfig + fmt.Sprintf(`
resource "hevo_transformation_job_state" "s" {
  job_id = "9"
  paused = %t
}
`, paused)
}

func TestTransformationJobStateResourceMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeJob{exists: true, status: "ACTIVE", job: map[string]any{"job_name": "Nightly build"}}
	fake.register(client)

	calls := func(enables, disables int) func(*terraformState) error {
		return func(*terraformState) error {
			if fake.enables != enables || fake.disables != disables {
				return fmt.Errorf("enables, disables = %d, %d; want %d, %d", fake.enables, fake.disables, enables, disables)
			}

			return nil
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				// Already active: nothing is sent.
				Config: jobStateConfig(false),
				Check:  calls(0, 0),
			},
			{
				Config: jobStateConfig(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_job_state.s", "paused", "true"),
					calls(0, 1),
				),
			},
			{
				// Enabled in the Hevo UI: drift.
				PreConfig:          func() { fake.setStatus("ACTIVE") },
				Config:             jobStateConfig(true),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				// A FAILED job is enabled again.
				PreConfig: func() { fake.setStatus("FAILED") },
				Config:    jobStateConfig(false),
				Check:     calls(1, 1),
			},
			{
				ResourceName:            "hevo_transformation_job_state.s",
				ImportState:             true,
				ImportStateId:           "9",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"timeouts"},
			},
		},
	})
}
