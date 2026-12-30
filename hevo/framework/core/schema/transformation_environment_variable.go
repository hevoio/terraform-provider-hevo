package schema

import (
	"regexp"

	"github.com/hashicorp/terraform-plugin-framework-validators/mapvalidator"
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

// TransformationEnvironmentVariableResourceSchema is the schema of
// hevo_transformation_environment_variable.
func TransformationEnvironmentVariableResourceSchema() schema.Schema {
	return schema.Schema{
		Description: "A dbt variable of a Transformation project: a project default and per-environment values, " +
			"read in dbt with `env_var()`. Set at least one value. Hevo masks the values of `DBT_ENV_SECRET_` " +
			"variables on read, so the provider keeps the values you set and can't see them change in Hevo. Values " +
			"are marked sensitive and are stored in state, so keep state encrypted.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "`<project_id>:<key>`.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"project_id": schema.StringAttribute{
				Required:      true,
				Description:   "The project, such as `hevo_transformation_project.x.id`. Changing it replaces the variable.",
				Validators:    numericIDs(),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"key": schema.StringAttribute{
				Required: true,
				Description: "The variable's key: `DBT_` followed by capital letters, digits and underscores. Keys that " +
					"start with `DBT_ENV_SECRET_` are secrets. Avoid keys that dbt reads as its own settings, such as " +
					"`DBT_TARGET` or `DBT_PROFILES_DIR`: they change how dbt runs. Changing it replaces the variable.",
				Validators: []validator.String{stringvalidator.RegexMatches(regexp.MustCompile(`^DBT_[A-Z0-9_]+$`),
					"must be DBT_ followed by capital letters, digits and underscores")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"project_default_value": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "The value used in environments without their own.",
				Validators:  []validator.String{stringvalidator.LengthBetween(1, 10000)},
			},
			"environment_values": schema.MapAttribute{
				Optional:    true,
				Sensitive:   true,
				ElementType: types.StringType,
				Description: "Values per environment, keyed by environment id, such as " +
					"`{ (hevo_transformation_environment.prod.id) = \"prod\" }`.",
				Validators: []validator.Map{
					numericIDKeys(),
					mapvalidator.ValueStringsAre(stringvalidator.LengthBetween(1, 10000)),
				},
			},
		},
	}
}
