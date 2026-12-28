package resources_test

import (
	"encoding/json"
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

const environmentPath = "/api/v2/transformer/projects/3/environments"

// fakeEnvironment is environment 2 of project 3. It records the body of every write.
type fakeEnvironment struct {
	mu     sync.Mutex
	exists bool
	env    map[string]any
	writes []map[string]any
}

func (f *fakeEnvironment) reply(req *http.Request) *http.Response {
	data := map[string]any{"id": 2, "created_at": 1760000000000, "created_by": 501}
	maps.Copy(data, f.env)

	body, _ := json.Marshal(map[string]any{"code": "Success", "data": data})

	return sdkmock.NewResponse(req, http.StatusOK, string(body))
}

func (f *fakeEnvironment) write(req *http.Request) *http.Response {
	body := map[string]any{}
	_ = json.NewDecoder(req.Body).Decode(&body)

	f.writes = append(f.writes, body)
	f.exists, f.env = true, body

	return f.reply(req)
}

func (f *fakeEnvironment) register(client *sdkmock.HTTPClient) {
	client.When(http.MethodPost, environmentPath).ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		return f.write(req), nil
	})

	client.When(http.MethodPut, environmentPath+"/2").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		return f.write(req), nil
	})

	client.When(http.MethodGet, environmentPath+"/2").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		if !f.exists {
			return sdkmock.NewResponse(req, http.StatusNotFound, `{"code": "RESOURCE_NOT_FOUND", "message": "gone"}`), nil
		}

		return f.reply(req), nil
	})

	client.When(http.MethodDelete, environmentPath+"/2").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.exists = false

		return f.reply(req), nil
	})
}

func (f *fakeEnvironment) lastWrite() map[string]any {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.writes[len(f.writes)-1]
}

func environmentConfig(extra string) string {
	return mock.ProviderConfig + fmt.Sprintf(`
resource "hevo_transformation_environment" "e" {
  project_id     = "3"
  name           = "Prod"
  type           = "PRODUCTION"
  default_schema = "analytics"
  destination_id = "7"
  %s
}
`, extra)
}

func TestTransformationEnvironmentResourceMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeEnvironment{}
	fake.register(client)

	expectBody := func(want map[string]any) func(*terraformState) error {
		return func(*terraformState) error {
			got, _ := json.Marshal(fake.lastWrite())
			expected, _ := json.Marshal(want)

			if string(got) != string(expected) {
				return fmt.Errorf("body = %s, want %s", got, expected)
			}

			return nil
		}
	}

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: environmentConfig(`
  use_custom_branch  = true
  custom_branch_name = "release"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_environment.e", "id", "2"),
					resource.TestCheckResourceAttr("hevo_transformation_environment.e", "destination_id", "7"),
					resource.TestCheckResourceAttr("hevo_transformation_environment.e", "custom_branch_name", "release"),
					expectBody(map[string]any{
						"name": "Prod", "type": "PRODUCTION", "use_custom_branch": true, "custom_branch_name": "release",
						"default_schema": "analytics", "destination_id": 7,
					}),
				),
			},
			{
				// Dropping the custom branch sends the whole environment with use_custom_branch false.
				Config: environmentConfig(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_environment.e", "use_custom_branch", "false"),
					resource.TestCheckNoResourceAttr("hevo_transformation_environment.e", "custom_branch_name"),
					expectBody(map[string]any{
						"name": "Prod", "type": "PRODUCTION", "use_custom_branch": false,
						"default_schema": "analytics", "destination_id": 7,
					}),
				),
			},
			{
				ResourceName:      "hevo_transformation_environment.e",
				ImportState:       true,
				ImportStateId:     "3:2",
				ImportStateVerify: true,
			},
		},
	})
}

func TestTransformationEnvironmentValidateConfig(t *testing.T) {
	t.Parallel()

	_, factories := mock.NewProvider()

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config:      environmentConfig(`use_custom_branch = true`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`Set custom_branch_name when use_custom_branch is true`),
			},
			{
				Config:      environmentConfig(`custom_branch_name = "release"`),
				PlanOnly:    true,
				ExpectError: regexp.MustCompile(`custom_branch_name is used only with use_custom_branch = true`),
			},
		},
	})
}
