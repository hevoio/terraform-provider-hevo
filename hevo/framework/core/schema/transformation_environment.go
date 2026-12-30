package schema

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

// TransformationEnvironmentResourceSchema is the schema of hevo_transformation_environment.
func TransformationEnvironmentResourceSchema() schema.Schema {
	return schema.Schema{
		Description: "An environment of a Transformation project: the Destination and schema its dbt runs build " +
			"into, and the branch they build from. Deleting it disables the active jobs that use it.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The environment's id, unique within the project.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": schema.StringAttribute{
				Required:      true,
				Description:   "The project, such as `hevo_transformation_project.x.id`. Changing it replaces the environment.",
				Validators:    numericIDs(),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The environment's name, unique within the project.",
			},
			"type": schema.StringAttribute{
				Required:    true,
				Description: "`STAGING` or `PRODUCTION`. A project has at most one environment of each type.",
				Validators:  []validator.String{stringvalidator.OneOf("STAGING", "PRODUCTION")},
			},
			"default_schema": schema.StringAttribute{
				Required:    true,
				Description: "The schema dbt builds into. Unique per Destination across the team's projects.",
			},
			"destination_id": schema.StringAttribute{
				Required:    true,
				Description: "The Destination dbt runs against, such as `hevo_destination.x.id`.",
				Validators:  numericIDs(),
			},
			"use_custom_branch": schema.BoolAttribute{
				Optional:    true,
				Computed:    true,
				Default:     booldefault.StaticBool(false),
				Description: "Build from `custom_branch_name` instead of the repository's default branch. Defaults to false.",
			},
			"custom_branch_name": schema.StringAttribute{
				Optional:    true,
				Description: "The branch to build from; set it, and only it, with `use_custom_branch = true`. It must exist.",
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				Description:   "When the environment was created, in RFC 3339.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				Description:   "The id of the user who created the environment.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}
