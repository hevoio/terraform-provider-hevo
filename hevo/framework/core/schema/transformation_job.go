package schema

import (
	"context"
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-timeouts/resource/timeouts"
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework-validators/listvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/setvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

const replacesJob = " Changing it replaces the job."

// TransformationJobResourceSchema is the schema of hevo_transformation_job.
func TransformationJobResourceSchema(ctx context.Context) schema.Schema {
	return schema.Schema{
		Description: "A Transformation job: dbt commands that run in an environment on a trigger. Hevo sets up a " +
			"job's schedule, webhook or Pipeline trigger in the background; the provider waits until the job is " +
			"`ACTIVE` or `FAILED`. A new job is enabled; pause it with `hevo_transformation_job_state`.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The job's id.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": schema.StringAttribute{
				Required:      true,
				Description:   "The project, such as `hevo_transformation_project.x.id`." + replacesJob,
				Validators:    numericIDs(),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"environment_id": schema.StringAttribute{
				Required:    true,
				Description: "The environment the job runs in, such as `hevo_transformation_environment.x.id`.",
				Validators:  numericIDs(),
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The job's name, unique within the project.",
			},
			"job_type": schema.StringAttribute{
				Required: true,
				Description: "`DEPLOY` runs on a schedule, after a Pipeline syncs, or on demand. `CI` runs on pull " +
					"requests and `MERGE` on merges; GitHub projects only." + replacesJob,
				Validators:    []validator.String{stringvalidator.OneOf("DEPLOY", "CI", "MERGE")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"trigger": schema.StringAttribute{
				Required: true,
				Description: "What starts a run: `SCHEDULED`, `ON_PIPELINE_SYNC` or `ON_DEMAND` for DEPLOY; " +
					"`ON_PULL_REQUEST` or `ON_DEMAND` for CI; `ON_MERGE` or `ON_DEMAND` for MERGE.",
				Validators: []validator.String{stringvalidator.OneOf(
					"SCHEDULED", "ON_PIPELINE_SYNC", "ON_DEMAND", "ON_PULL_REQUEST", "ON_MERGE")},
			},
			"dbt_commands": schema.ListAttribute{
				Required:    true,
				ElementType: types.StringType,
				Description: "The commands to run in order, such as `[\"dbt build\"]`. Leave out `dbt deps`: Hevo runs " +
					"it first.",
				Validators: []validator.List{
					listvalidator.SizeAtLeast(1),
					listvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 1024)),
				},
			},
			"schedule": transformationScheduleAttribute(),
			"integration_ids": schema.ListAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "The Pipeline whose syncs start an `ON_PIPELINE_SYNC` job, such as " +
					"`[hevo_pipeline.x.id]`: exactly one, and only for that trigger. The Pipeline must be running; a " +
					"new one starts paused, so add `depends_on` on its `hevo_pipeline_state`.",
				Validators: []validator.List{listvalidator.SizeBetween(1, 1), numericIDList()},
			},
			"deferral_environment_id": schema.StringAttribute{
				Optional: true,
				Description: "The environment a CI or MERGE job defers to, building only what changed. Until a DEPLOY " +
					"run has completed there, Hevo runs without deferral, and commands with a `state:` selector fail.",
				Validators: numericIDs(),
			},
			"run_source_freshness": schema.BoolAttribute{
				Optional:    true,
				Description: "Run `dbt source freshness` first. Required for DEPLOY jobs; others can't set it.",
			},
			"generate_docs_on_run": schema.BoolAttribute{
				Optional:    true,
				Description: "Run `dbt docs generate` last. Required for DEPLOY jobs; others can't set it.",
			},
			"status": schema.StringAttribute{
				Computed:    true,
				Description: "The job's status: `ACTIVE`, `DISABLED` or `FAILED` once settled.",
			},
			"status_reason": schema.StringAttribute{
				Computed:    true,
				Description: "Why the job is `FAILED`, when it is.",
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				Description:   "When the job was created, in RFC 3339.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				Description:   "The id of the user who created the job.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"timeouts": timeouts.Attributes(ctx, timeouts.Opts{Create: true, Update: true, Delete: true}),
		},
	}
}

func transformationScheduleAttribute() schema.SingleNestedAttribute {
	return schema.SingleNestedAttribute{
		Optional:    true,
		Description: "When a `SCHEDULED` job runs; required for that trigger and not allowed for others.",
		Attributes: map[string]schema.Attribute{
			"schedule_type": schema.StringAttribute{
				Required: true,
				Description: "`TIME_OF_DAY` (set `run_at`), `FIXED_INTERVAL` (set `interval_hours`) or `CRON` " +
					"(set `cron_expression`).",
				Validators: []validator.String{stringvalidator.OneOf("TIME_OF_DAY", "FIXED_INTERVAL", "CRON")},
			},
			"run_at": schema.StringAttribute{
				Optional:    true,
				Description: "The UTC time of a `TIME_OF_DAY` schedule, as `HH:MM`.",
				Validators: []validator.String{stringvalidator.RegexMatches(
					regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`), "must be a 24-hour time such as 02:30")},
			},
			"interval_hours": schema.Int64Attribute{
				Optional:    true,
				Description: "The hours between runs of a `FIXED_INTERVAL` schedule, from 1 to 24.",
				Validators:  []validator.Int64{int64validator.Between(1, 24)},
			},
			"cron_expression": schema.StringAttribute{
				Optional:    true,
				Description: "A five-field cron expression in UTC, at least 5 minutes between runs.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 128)},
			},
			"run_on_days": schema.SetAttribute{
				Optional:    true,
				ElementType: types.StringType,
				Description: "Limits a `TIME_OF_DAY` or `FIXED_INTERVAL` schedule to these days, such as " +
					"`[\"MONDAY\", \"FRIDAY\"]`. Leave it out to run every day.",
				Validators: []validator.Set{
					setvalidator.SizeAtLeast(1),
					setvalidator.ValueStringsAre(stringvalidator.OneOf(
						"SUNDAY", "MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY", "SATURDAY")),
				},
			},
		},
	}
}
