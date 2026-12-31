package resources_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	sdkmock "github.com/hevoio/hevo-go-sdk/tests/mock"

	"github.com/hevoio/terraform-provider-hevo/hevo/tests/mock"
)

const variablePath = "/api/v2/transformer/projects/3/environments/variables"

// fakeVariable stores one variable of project 3, masking secret values on read like Hevo.
type fakeVariable struct {
	mu     sync.Mutex
	key    string
	stored map[string]any
	writes []map[string]any
	exists bool
	// createStatus, when set, fails the next create with it; createSaves says whether it saved first.
	createStatus int
	createSaves  bool
}

func (f *fakeVariable) reply(req *http.Request) *http.Response {
	data := map[string]any{"key": f.key}
	secret := regexp.MustCompile(`^DBT_ENV_SECRET_`).MatchString(f.key)
	mask := func(v any) any {
		if secret {
			return "**********"
		}

		return v
	}

	if v, ok := f.stored["project_default_value"]; ok {
		data["project_default_value"] = mask(v)
	}

	if values, ok := f.stored["environment_values"].([]any); ok {
		masked := []any{}

		for _, ev := range values {
			m, _ := ev.(map[string]any)
			masked = append(masked, map[string]any{"environment_id": m["environment_id"], "value": mask(m["value"])})
		}

		data["environment_values"] = masked
	}

	body, _ := json.Marshal(map[string]any{"code": "Success", "data": data})

	return sdkmock.NewResponse(req, http.StatusOK, string(body))
}

func (f *fakeVariable) register(client *sdkmock.HTTPClient, key string) {
	f.key = key
	path := variablePath + "/" + key

	client.When(http.MethodPost, variablePath).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		if f.exists {
			return sdkmock.NewResponse(req, http.StatusConflict, `{"code": "RESOURCE_CONFLICT", "message": "exists"}`), nil
		}

		body := map[string]any{}
		_ = json.NewDecoder(req.Body).Decode(&body)

		if status := f.createStatus; status != 0 {
			f.createStatus = 0
			if f.createSaves {
				f.writes = append(f.writes, body)
				f.stored, f.exists = body, true
			}

			return sdkmock.NewResponse(req, status, `{"code": "INTERNAL_ERROR", "message": "gateway timeout"}`), nil
		}

		f.writes = append(f.writes, body)
		f.stored, f.exists = body, true

		return f.reply(req), nil
	})

	client.When(http.MethodPut, path).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		body := map[string]any{}
		_ = json.NewDecoder(req.Body).Decode(&body)

		f.writes = append(f.writes, body)
		f.stored = body

		return f.reply(req), nil
	})

	client.When(http.MethodGet, path).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		if !f.exists {
			return sdkmock.NewResponse(req, http.StatusNotFound, `{"code": "RESOURCE_NOT_FOUND", "message": "gone"}`), nil
		}

		return f.reply(req), nil
	})

	client.When(http.MethodDelete, path).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.exists = false

		return f.reply(req), nil
	})
}

func (f *fakeVariable) expectLastWrite(want string) func(*terraformState) error {
	return func(*terraformState) error {
		f.mu.Lock()
		defer f.mu.Unlock()

		got, _ := json.Marshal(f.writes[len(f.writes)-1])
		if string(got) != want {
			return fmt.Errorf("body = %s, want %s", got, want)
		}

		return nil
	}
}

func variableConfig(key, values string) string {
	return mock.ProviderConfig + fmt.Sprintf(`
resource "hevo_transformation_environment_variable" "v" {
  project_id = "3"
  key        = %q
  %s
}
`, key, values)
}

func TestTransformationEnvironmentVariableResourceMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeVariable{}
	fake.register(client, "DBT_TARGET")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: variableConfig("DBT_TARGET", `
  project_default_value = "dev"
  environment_values    = { "2" = "prod", "1" = "stage" }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_environment_variable.v", "id", "3:DBT_TARGET"),
					resource.TestCheckResourceAttr("hevo_transformation_environment_variable.v", "environment_values.2", "prod"),
					fake.expectLastWrite(`{"environment_values":[{"environment_id":1,"value":"stage"},`+
						`{"environment_id":2,"value":"prod"}],"key":"DBT_TARGET","project_default_value":"dev"}`),
				),
			},
			{
				// Removing a value deletes it: the update replaces all of them.
				Config: variableConfig("DBT_TARGET", `environment_values = { "2" = "prod" }`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr("hevo_transformation_environment_variable.v", "project_default_value"),
					fake.expectLastWrite(`{"environment_values":[{"environment_id":2,"value":"prod"}]}`),
				),
			},
			{
				ResourceName:      "hevo_transformation_environment_variable.v",
				ImportState:       true,
				ImportStateId:     "3:DBT_TARGET",
				ImportStateVerify: true,
			},
		},
	})
}

func TestTransformationEnvironmentVariableSecretMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeVariable{}
	fake.register(client, "DBT_ENV_SECRET_TOKEN")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				// Hevo masks the value on read; the plan stays empty because the configured value is kept.
				Config: variableConfig("DBT_ENV_SECRET_TOKEN", `environment_values = { "2" = "s3cret" }`),
				Check: resource.TestCheckResourceAttr("hevo_transformation_environment_variable.v",
					"environment_values.2", "s3cret"),
			},
			{
				Config: variableConfig("DBT_ENV_SECRET_TOKEN", `environment_values = { "2" = "rotated" }`),
				Check:  fake.expectLastWrite(`{"environment_values":[{"environment_id":2,"value":"rotated"}]}`),
			},
		},
	})
}

func TestTransformationEnvironmentVariableErrorsMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeVariable{exists: true, stored: map[string]any{"project_default_value": "x"}}
	fake.register(client, "DBT_TARGET")

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config:      variableConfig("DBT_TARGET", ""),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Set project_default_value, environment_values, or both`),
			},
			{
				Config:      variableConfig("dbt_target", `project_default_value = "x"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`must be DBT_ followed by capital letters`),
			},
			{
				Config:      variableConfig("DBT_TARGET", `environment_values = { "2" = "" }`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`string length must be between 1 and 10000`),
			},
			{
				Config:      variableConfig("DBT_TARGET", `project_default_value = "x"`),
				ExpectError: regexp.MustCompile(`Project 3 already has DBT_TARGET`),
			},
		},
	})
}

func TestTransformationEnvironmentVariableEmptyValuesMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeVariable{}
	fake.register(client, "DBT_TARGET")

	empty := variableConfig("DBT_TARGET", `
  project_default_value = "dev"
  environment_values    = {}`)
	withProd := variableConfig("DBT_TARGET", `
  project_default_value = "dev"
  environment_values    = { "2" = "prod" }`)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				// An empty map stays empty in state, so the next plan has no change.
				Config: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_environment_variable.v", "environment_values.%", "0"),
					fake.expectLastWrite(`{"key":"DBT_TARGET","project_default_value":"dev"}`),
				),
			},
			{
				// A value added in the Hevo UI is drift.
				PreConfig: func() {
					fake.mu.Lock()
					defer fake.mu.Unlock()

					fake.stored["environment_values"] = []any{map[string]any{"environment_id": 2, "value": "ui"}}
				},
				Config:             empty,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: withProd,
				Check:  fake.expectLastWrite(`{"environment_values":[{"environment_id":2,"value":"prod"}],"project_default_value":"dev"}`),
			},
			{
				// Every value removed in the Hevo UI is still drift.
				PreConfig: func() {
					fake.mu.Lock()
					defer fake.mu.Unlock()

					delete(fake.stored, "environment_values")
				},
				Config:             withProd,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: empty,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_environment_variable.v", "environment_values.%", "0"),
					fake.expectLastWrite(`{"project_default_value":"dev"}`),
				),
			},
			{
				Config: variableConfig("DBT_TARGET", `project_default_value = "dev"`),
				Check:  resource.TestCheckNoResourceAttr("hevo_transformation_environment_variable.v", "environment_values"),
			},
			{
				// An import leaves the attribute out when Hevo has no values.
				ResourceName:      "hevo_transformation_environment_variable.v",
				ImportState:       true,
				ImportStateId:     "3:DBT_TARGET",
				ImportStateVerify: true,
			},
		},
	})
}

func TestTransformationEnvironmentVariableCreateRecoveryMock(t *testing.T) {
	t.Parallel()

	t.Run("saved before the error", func(t *testing.T) {
		t.Parallel()

		client, factories := mock.NewProvider()
		fake := &fakeVariable{createStatus: http.StatusGatewayTimeout, createSaves: true}
		fake.register(client, "DBT_TARGET")

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: factories,
			Steps: []resource.TestStep{{
				Config: variableConfig("DBT_TARGET", `project_default_value = "dev"`),
				Check:  resource.TestCheckResourceAttr("hevo_transformation_environment_variable.v", "id", "3:DBT_TARGET"),
			}},
		})
	})

	t.Run("not saved", func(t *testing.T) {
		t.Parallel()

		client, factories := mock.NewProvider()
		fake := &fakeVariable{createStatus: http.StatusGatewayTimeout}
		fake.register(client, "DBT_TARGET")

		resource.UnitTest(t, resource.TestCase{
			ProtoV6ProviderFactories: factories,
			Steps: []resource.TestStep{{
				Config:      variableConfig("DBT_TARGET", `project_default_value = "dev"`),
				ExpectError: regexp.MustCompile(`Unable to save the variable`),
			}},
		})
	})
}
