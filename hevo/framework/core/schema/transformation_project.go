package schema

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/stringvalidator"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
)

const replacesProject = " Changing it replaces the project, deleting its environments, variables and jobs."

// TransformationProjectResourceSchema is the schema of hevo_transformation_project.
func TransformationProjectResourceSchema() schema.Schema {
	return schema.Schema{
		Description: "A Transformation project: a dbt project in a Git repository. Deleting it deletes its " +
			"environments, variables and jobs.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				Computed:      true,
				Description:   "The project's id.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"name": schema.StringAttribute{
				Required:    true,
				Description: "The project's name, unique within the team.",
			},
			"git_provider": schema.StringAttribute{
				Required: true,
				Description: "`github` to read the repository through the Hevo Transformations app, or `git_clone` to " +
					"clone it over SSH with a `hevo_git_ssh_key`." + replacesProject,
				Validators:    []validator.String{stringvalidator.OneOf("github", "git_clone")},
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"repo_url": schema.StringAttribute{
				Required: true,
				Description: "The repository: `https://github.com/<owner>/<repo>` for `github`, or an SSH URL such as " +
					"`git@bitbucket.org:<workspace>/<repo>.git` for `git_clone`. A repository belongs to one project " +
					"of the team." + replacesProject + " Hevo checks the new URL only after the old project is deleted, " +
					"so a URL that doesn't match `git_provider` fails the apply with the old project gone.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"account_id": schema.StringAttribute{
				Required: true,
				Description: "For `github`, a GitHub account from the `hevo_git_accounts` data source; the API key's " +
					"user must have linked GitHub in Hevo. For `git_clone`, a `hevo_git_ssh_key` id." + replacesProject,
				Validators:    numericIDs(),
				PlanModifiers: []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"project_subdirectory": schema.StringAttribute{
				Optional: true,
				Description: "The folder of the repository that holds `dbt_project.yml`. Leave it out for the root. " +
					"Hevo checks the folder when a job runs, not when the project is created, so a missing folder " +
					"fails the job's runs.",
			},
			"repo_name": schema.StringAttribute{
				Computed:      true,
				Description:   "The repository's name.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_at": schema.StringAttribute{
				Computed:      true,
				Description:   "When the project was created, in RFC 3339.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"created_by": schema.StringAttribute{
				Computed:      true,
				Description:   "The id of the user who created the project.",
				PlanModifiers: []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}
