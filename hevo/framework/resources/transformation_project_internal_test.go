package resources

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)

func TestTransformationProjectModifyPlanWarnings(t *testing.T) {
	t.Parallel()

	base := map[string]string{
		"id": "3", "name": "Analytics", "git_provider": "git_clone",
		"repo_url": "git@bitbucket.org:acme/one.git", "account_id": "203",
	}

	tests := []struct {
		name     string
		change   map[string]string
		expected []string
	}{
		{name: "rename does not warn", change: map[string]string{"name": "Renamed"}},
		{
			name:     "new repo with the same key",
			change:   map[string]string{"repo_url": "git@bitbucket.org:acme/two.git"},
			expected: []string{"will be replaced", "reuses the old project's SSH key"},
		},
		{
			name:     "new repo with a new key",
			change:   map[string]string{"repo_url": "git@bitbucket.org:acme/two.git", "account_id": "204"},
			expected: []string{"will be replaced"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := &transformationProject{}
			planned := maps.Clone(base)
			maps.Copy(planned, tt.change)

			stateValue, schemaResp := pipelineValue(t, r, base)
			planValue, _ := pipelineValue(t, r, planned)

			req := resource.ModifyPlanRequest{
				State: tfsdk.State{Schema: schemaResp.Schema, Raw: stateValue},
				Plan:  tfsdk.Plan{Schema: schemaResp.Schema, Raw: planValue},
			}
			resp := resource.ModifyPlanResponse{Plan: req.Plan}

			r.ModifyPlan(context.Background(), req, &resp)

			warnings := resp.Diagnostics.Warnings()
			if len(warnings) != len(tt.expected) {
				t.Fatalf("warnings = %v, want %d", warnings, len(tt.expected))
			}

			for i, want := range tt.expected {
				if !strings.Contains(warnings[i].Summary(), want) {
					t.Errorf("warning %d = %q, want it to mention %q", i, warnings[i].Summary(), want)
				}
			}
		})
	}
}
