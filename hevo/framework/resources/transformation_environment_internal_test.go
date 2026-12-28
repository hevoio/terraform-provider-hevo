package resources

import "testing"

func TestTransformationEnvironmentModifyPlanWarnings(t *testing.T) {
	t.Parallel()

	base := map[string]string{
		"id": "2", "project_id": "3", "name": "Prod", "type": "PRODUCTION", "default_schema": "analytics",
		"destination_id": "7",
	}

	tests := []struct {
		name   string
		change map[string]string
		warns  bool
	}{
		{name: "new schema does not warn", change: map[string]string{"default_schema": "marts"}},
		{name: "new project", change: map[string]string{"project_id": "4"}, warns: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			checkReplaceWarning(t, &transformationEnvironment{}, base, tt.change, tt.warns)
		})
	}
}
