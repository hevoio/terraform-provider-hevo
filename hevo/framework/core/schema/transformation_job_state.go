package schema

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
)

// TransformationJobStateResourceSchema is the schema of hevo_transformation_job_state.
func TransformationJobStateResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "Whether a Transformation job's trigger is on or paused. A paused job keeps its settings and " +
			"stays paused across edits. Removing this resource leaves the job as it is.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The job's id.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"job_id": schema.StringAttribute{
				Required:      true,
				Description:   "The job, such as `hevo_transformation_job.x.id`.",
				Validators:    numericIDs(),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"paused": schema.BoolAttribute{
				Required: true,
				Description: "true disables the job: its trigger stops, and a run in progress finishes. false " +
					"enables it. A `FAILED` job reads as paused, so false enables it again, retrying its trigger setup.",
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Create: true, Update: true}),
		},
	}
}
