package resources

import (
	"context"
	"maps"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
)

func TestTransformationEnvironmentVariableModifyPlanWarnings(t *testing.T) {
	t.Parallel()

	base := map[string]string{
		"id": "3:DBT_TARGET", "project_id": "3", "key": "DBT_TARGET", "project_default_value": "dev",
	}

	tests := []struct {
		name   string
		change map[string]string
		warns  bool
	}{
		{name: "new value does not warn", change: map[string]string{"project_default_value": "prod"}},
		{name: "new key", change: map[string]string{"key": "DBT_SCHEMA"}, warns: true},
		{name: "new project", change: map[string]string{"project_id": "4"}, warns: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			checkReplaceWarning(t, &transformationEnvironmentVariable{}, base, tt.change, tt.warns)
		})
	}
}

// checkReplaceWarning runs r's ModifyPlan from base to base with change and checks that it warns of
// a replacement only when warns is set.
func checkReplaceWarning(t *testing.T, r resource.ResourceWithModifyPlan, base, change map[string]string, warns bool) {
	t.Helper()

	planned := maps.Clone(base)
	maps.Copy(planned, change)

	stateValue, schemaResp := pipelineValue(t, r, base)
	planValue, _ := pipelineValue(t, r, planned)

	req := resource.ModifyPlanRequest{
		State: tfsdk.State{Schema: schemaResp.Schema, Raw: stateValue},
		Plan:  tfsdk.Plan{Schema: schemaResp.Schema, Raw: planValue},
	}
	resp := resource.ModifyPlanResponse{Plan: req.Plan}

	r.ModifyPlan(context.Background(), req, &resp)

	warnings := resp.Diagnostics.Warnings()
	if !warns {
		if len(warnings) != 0 {
			t.Fatalf("warnings = %v, want none", warnings)
		}

		return
	}

	if len(warnings) != 1 || !strings.Contains(warnings[0].Summary(), "will be replaced") {
		t.Fatalf("warnings = %v, want one replacement warning", warnings)
	}
}
