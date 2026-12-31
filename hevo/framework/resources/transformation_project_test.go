package resources_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
	sdkmock "github.com/hevoio/hevo-go-sdk/tests/mock"

	"github.com/hevoio/terraform-provider-hevo/hevo/tests/mock"
)

// fakeProjects is an in-memory projects API holding project 3 once created, and SSH key 203.
type fakeProjects struct {
	mu           sync.Mutex
	exists       bool
	name         string
	repoURL      string
	gitProvider  string
	accountID    int64
	subdirectory string
	updates      []map[string]any
	deletes      int
	createStatus int
}

func (f *fakeProjects) project() map[string]any {
	p := map[string]any{
		"id": 3, "name": f.name, "repo_url": f.repoURL, "repo_name": "dbt-analytics", "git_provider": f.gitProvider,
		"git_account_id": f.accountID, "created_at": 1760000000000, "created_by": 501,
	}
	if f.subdirectory != "" {
		p["project_subdirectory"] = f.subdirectory
	}

	return p
}

func (f *fakeProjects) reply(req *http.Request, status int, code string) *http.Response {
	body, _ := json.Marshal(map[string]any{"code": code, "data": f.project()})

	return sdkmock.NewResponse(req, status, string(body))
}

func (f *fakeProjects) register(client *sdkmock.HTTPClient) {
	client.When(http.MethodPost, "/api/v2/transformer/projects").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		var body struct {
			ProjectName         string `json:"project_name"`
			RepoURL             string `json:"repo_url"`
			GitProvider         string `json:"git_provider"`
			AccountID           int64  `json:"account_id"`
			ProjectSubdirectory string `json:"project_subdirectory"`
		}

		_ = json.NewDecoder(req.Body).Decode(&body)

		f.exists, f.name, f.gitProvider, f.accountID, f.subdirectory = true, body.ProjectName, body.GitProvider,
			body.AccountID, normalizeSubdirectory(body.ProjectSubdirectory)
		// Hevo stores GitHub URLs without ".git".
		f.repoURL = regexp.MustCompile(`\.git$`).ReplaceAllString(body.RepoURL, "")

		if f.createStatus != 0 {
			status := f.createStatus
			f.createStatus = 0

			return sdkmock.NewResponse(req, status, `{"code": "INTERNAL_ERROR", "message": "gateway timeout"}`), nil
		}

		return f.reply(req, http.StatusOK, "Success"), nil
	})

	client.When(http.MethodGet, "/api/v2/transformer/projects").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		data := []any{}
		if f.exists {
			data = append(data, f.project())
		}

		body, _ := json.Marshal(map[string]any{"code": "Success", "data": data, "next_cursor": nil, "has_more": false})

		return sdkmock.NewResponse(req, http.StatusOK, string(body)), nil
	})

	client.When(http.MethodGet, "/api/v2/transformer/projects/3").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		if !f.exists {
			return sdkmock.NewResponse(req, http.StatusNotFound, `{"code": "RESOURCE_NOT_FOUND", "message": "gone"}`), nil
		}

		return f.reply(req, http.StatusOK, "Success"), nil
	})

	client.When(http.MethodPut, "/api/v2/transformer/projects/3").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		body := map[string]any{}
		_ = json.NewDecoder(req.Body).Decode(&body)
		f.updates = append(f.updates, body)

		f.name, _ = body["project_name"].(string)
		if sub, ok := body["project_subdirectory"].(string); ok {
			f.subdirectory = normalizeSubdirectory(sub)
		}

		return f.reply(req, http.StatusOK, "Success"), nil
	})

	client.When(http.MethodDelete, "/api/v2/transformer/projects/3").ThenCall(func(req *http.Request) (*http.Response, error) {
		f.mu.Lock()
		defer f.mu.Unlock()

		f.deletes++
		f.exists = false

		return f.reply(req, http.StatusAccepted, "Accepted"), nil
	})
}

// normalizeSubdirectory stores a subdirectory like Hevo: no leading or trailing slashes and no empty
// or "." segments.
func normalizeSubdirectory(dir string) string {
	var segments []string

	for segment := range strings.SplitSeq(dir, "/") {
		if s := strings.TrimSpace(segment); s != "" && s != "." {
			segments = append(segments, s)
		}
	}

	return strings.Join(segments, "/")
}

func (f *fakeProjects) setName(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.name = name
}

func projectConfig(name, subdirectory string) string {
	sub := ""
	if subdirectory != "" {
		sub = fmt.Sprintf("project_subdirectory = %q", subdirectory)
	}

	return mock.ProviderConfig + fmt.Sprintf(`
resource "hevo_transformation_project" "p" {
  name         = %q
  git_provider = "github"
  repo_url     = "https://github.com/acme/dbt-analytics.git"
  account_id   = "11"
  %s
}
`, name, sub)
}

func TestTransformationProjectResourceMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeProjects{}
	fake.register(client)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: projectConfig("Analytics", "dbt"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_project.p", "id", "3"),
					// The configured ".git" spelling is kept although Hevo stores the URL without it.
					resource.TestCheckResourceAttr("hevo_transformation_project.p", "repo_url",
						"https://github.com/acme/dbt-analytics.git"),
					resource.TestCheckResourceAttr("hevo_transformation_project.p", "repo_name", "dbt-analytics"),
					resource.TestCheckResourceAttr("hevo_transformation_project.p", "created_by", "501"),
					resource.TestCheckResourceAttr("hevo_transformation_project.p", "created_at", "2025-10-09T08:53:20Z"),
				),
			},
			{
				// Renamed in the Hevo UI: drift.
				PreConfig:          func() { fake.setName("UI name") },
				Config:             projectConfig("Analytics", "dbt"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				// Removing the subdirectory sends an empty one, since the API keeps an omitted one.
				Config: projectConfig("Analytics v2", ""),
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PreApply: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("hevo_transformation_project.p", plancheck.ResourceActionUpdate),
					},
				},
				Check: func(*terraformState) error {
					last := fake.updates[len(fake.updates)-1]
					if last["project_subdirectory"] != "" || last["project_name"] != "Analytics v2" {
						return fmt.Errorf("update body = %v", last)
					}

					return nil
				},
			},
			{
				ResourceName:      "hevo_transformation_project.p",
				ImportState:       true,
				ImportStateId:     "3",
				ImportStateVerify: true,
				// Hevo stores the URL without ".git"; an imported project takes Hevo's spelling.
				ImportStateVerifyIgnore: []string{"repo_url"},
			},
		},
		CheckDestroy: func(*terraformState) error {
			if fake.deletes != 1 {
				return fmt.Errorf("deletes = %d, want 1", fake.deletes)
			}

			return nil
		},
	})
}

func TestTransformationProjectCreateRecoveryMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeProjects{createStatus: http.StatusGatewayTimeout}
	fake.register(client)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: projectConfig("Analytics", ""),
			Check:  resource.TestCheckResourceAttr("hevo_transformation_project.p", "id", "3"),
		}},
	})
}

func TestGitSSHKeyResourceMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	key := `{"code": "Success", "data": {"id": 203, "public_key": "ssh-ed25519 AAAA hevo", "fingerprint": "SHA256:abc"}}`
	created := client.When(http.MethodPost, "/api/v2/transformer/git-ssh-keys").ThenReply(http.StatusOK, key)
	client.When(http.MethodGet, "/api/v2/transformer/git-ssh-keys/203").ThenReply(http.StatusOK, key)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: mock.ProviderConfig + `resource "hevo_git_ssh_key" "k" {}`,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_git_ssh_key.k", "id", "203"),
					resource.TestCheckResourceAttr("hevo_git_ssh_key.k", "public_key", "ssh-ed25519 AAAA hevo"),
					resource.TestCheckResourceAttr("hevo_git_ssh_key.k", "fingerprint", "SHA256:abc"),
				),
			},
			{
				ResourceName:      "hevo_git_ssh_key.k",
				ImportState:       true,
				ImportStateId:     "203",
				ImportStateVerify: true,
			},
		},
		CheckDestroy: func(*terraformState) error {
			if created.Interactions != 1 {
				return fmt.Errorf("creates = %d, want 1", created.Interactions)
			}

			return nil
		},
	})
}

func TestTransformationProjectSubdirectorySpellingMock(t *testing.T) {
	t.Parallel()

	client, factories := mock.NewProvider()
	fake := &fakeProjects{}
	fake.register(client)

	resource.UnitTest(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				// Hevo stores "dbt"; the configured spelling is kept, so the next plan has no change.
				Config: projectConfig("Analytics", "./dbt/"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("hevo_transformation_project.p", "project_subdirectory", "./dbt/"),
					func(*terraformState) error {
						if fake.subdirectory != "dbt" {
							return fmt.Errorf("stored subdirectory = %q, want dbt", fake.subdirectory)
						}

						return nil
					},
				),
			},
			{
				Config: projectConfig("Analytics v2", "./dbt/"),
				Check:  resource.TestCheckResourceAttr("hevo_transformation_project.p", "project_subdirectory", "./dbt/"),
			},
			{
				// A different directory in the Hevo UI is drift.
				PreConfig: func() {
					fake.mu.Lock()
					defer fake.mu.Unlock()

					fake.subdirectory = "models"
				},
				Config:             projectConfig("Analytics v2", "./dbt/"),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: projectConfig("Analytics v2", "/"),
				Check:  resource.TestCheckResourceAttr("hevo_transformation_project.p", "project_subdirectory", "/"),
			},
		},
	})
}
