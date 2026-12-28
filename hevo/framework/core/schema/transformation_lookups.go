package schema

import (
	"github.com/hashicorp/terraform-plugin-framework-validators/int64validator"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/schema/validator"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func requiredString(description string) schema.StringAttribute {
	return schema.StringAttribute{Required: true, Description: description}
}

func optionalStrings(description string) schema.ListAttribute {
	return schema.ListAttribute{Optional: true, ElementType: types.StringType, Description: description}
}

// GitAccountsDatasourceSchema is the schema of the hevo_git_accounts data source.
func GitAccountsDatasourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Lists the GitHub accounts where the Hevo GitHub App is installed and that the API key's user " +
			"can reach: the `account_id` of a GitHub `hevo_transformation_project`.",
		Attributes: map[string]schema.Attribute{
			"accounts": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The accounts.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":           computedString("The account's id."),
					"name":         computedString("The GitHub user or organization name."),
					"account_type": computedString("`USER` or `ORGANIZATION`."),
					"git_provider": computedString("`github`."),
				}},
			},
		},
	}
}

func transformationProjectAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name":                 computedString("The project's name."),
		"git_provider":         computedString("`github` or `git_clone`."),
		"repo_url":             computedString("The repository's URL."),
		"repo_name":            computedString("The repository's name."),
		"account_id":           computedString("The GitHub account or SSH key the project reads the repository with."),
		"project_subdirectory": computedString("The folder that holds `dbt_project.yml`; null for the root."),
		"created_at":           computedString("When the project was created, in RFC 3339."),
		"created_by":           computedString("The id of the user who created the project."),
	}
}

// TransformationProjectDatasourceSchema is the schema of the hevo_transformation_project data source.
func TransformationProjectDatasourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Reads one Transformation project.",
		Attributes:  withID(transformationProjectAttributes(), requiredString("The project's id.")),
	}
}

// TransformationProjectsDatasourceSchema is the schema of the hevo_transformation_projects data source.
func TransformationProjectsDatasourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Lists the team's Transformation projects, newest first.",
		Attributes: map[string]schema.Attribute{
			"projects": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The projects.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: withID(transformationProjectAttributes(), computedString("The project's id.")),
				},
			},
		},
	}
}

func transformationEnvironmentAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name":               computedString("The environment's name."),
		"type":               computedString("`STAGING` or `PRODUCTION`."),
		"default_schema":     computedString("The schema dbt builds into."),
		"destination_id":     computedString("The Destination dbt runs against."),
		"use_custom_branch":  schema.BoolAttribute{Computed: true, Description: "Whether runs build from `custom_branch_name`."},
		"custom_branch_name": computedString("The branch runs build from when `use_custom_branch` is true."),
		"created_at":         computedString("When the environment was created, in RFC 3339."),
		"created_by":         computedString("The id of the user who created the environment."),
	}
}

// TransformationEnvironmentDatasourceSchema is the schema of the hevo_transformation_environment
// data source.
func TransformationEnvironmentDatasourceSchema() schema.Schema {
	attrs := withID(transformationEnvironmentAttributes(), requiredString("The environment's id."))
	attrs["project_id"] = requiredString("The project.")

	return schema.Schema{Description: "Reads one environment of a Transformation project.", Attributes: attrs}
}

// TransformationEnvironmentsDatasourceSchema is the schema of the hevo_transformation_environments
// data source.
func TransformationEnvironmentsDatasourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Lists a Transformation project's environments, newest first.",
		Attributes: map[string]schema.Attribute{
			"project_id": requiredString("The project."),
			"environments": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The environments.",
				NestedObject: schema.NestedAttributeObject{
					Attributes: withID(transformationEnvironmentAttributes(), computedString("The environment's id.")),
				},
			},
		},
	}
}

func variableValueAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"project_default_value": schema.StringAttribute{
			Computed: true, Sensitive: true,
			Description: "The value used in environments without their own; null when unset.",
		},
		"environment_values": schema.MapAttribute{
			Computed: true, Sensitive: true, ElementType: types.StringType,
			Description: "Values per environment, keyed by environment id.",
		},
	}
}

const maskedNote = " Values of `DBT_ENV_SECRET_` variables read as `**********`."

// TransformationEnvironmentVariablesDatasourceSchema is the schema of the
// hevo_transformation_environment_variables data source.
func TransformationEnvironmentVariablesDatasourceSchema() schema.Schema {
	variable := variableValueAttributes()
	variable["key"] = computedString("The variable's key.")

	return schema.Schema{
		Description: "Reads a Transformation project's whole variables table." + maskedNote,
		Attributes: map[string]schema.Attribute{
			"project_id": requiredString("The project."),
			"environments": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The project's environments, the columns of the table.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"environment_id":   computedString("The environment's id."),
					"environment_name": computedString("The environment's name."),
				}},
			},
			"variables": schema.ListNestedAttribute{
				Computed:     true,
				Description:  "The variables.",
				NestedObject: schema.NestedAttributeObject{Attributes: variable},
			},
		},
	}
}

// TransformationEnvironmentVariableDatasourceSchema is the schema of the
// hevo_transformation_environment_variable data source.
func TransformationEnvironmentVariableDatasourceSchema() schema.Schema {
	attrs := variableValueAttributes()
	attrs["project_id"] = requiredString("The project.")
	attrs["key"] = requiredString("The variable's key.")

	return schema.Schema{Description: "Reads one dbt variable of a Transformation project." + maskedNote, Attributes: attrs}
}

func transformationJobSummaryAttributes() map[string]schema.Attribute {
	return map[string]schema.Attribute{
		"name":           computedString("The job's name."),
		"job_type":       computedString("`DEPLOY`, `CI` or `MERGE`."),
		"trigger":        computedString("What starts a run."),
		"status":         computedString("The job's status, for example `ACTIVE` or `DISABLED`."),
		"status_reason":  computedString("Why the job is `FAILED`, when it is."),
		"project_id":     computedString("The project."),
		"environment_id": computedString("The environment the job runs in."),
		"created_at":     computedString("When the job was created, in RFC 3339."),
		"created_by":     computedString("The id of the user who created the job."),
	}
}

// TransformationJobDatasourceSchema is the schema of the hevo_transformation_job data source.
func TransformationJobDatasourceSchema() schema.Schema {
	attrs := withID(transformationJobSummaryAttributes(), requiredString("The job's id."))
	attrs["dbt_commands"] = schema.ListAttribute{
		Computed: true, ElementType: types.StringType,
		Description: "The job's commands, without the `dbt deps` Hevo runs first.",
	}
	attrs["schedule"] = schema.SingleNestedAttribute{
		Computed:    true,
		Description: "When a `SCHEDULED` job runs.",
		Attributes: map[string]schema.Attribute{
			"schedule_type":   computedString("`TIME_OF_DAY`, `FIXED_INTERVAL` or `CRON`."),
			"run_at":          computedString("The UTC time of a `TIME_OF_DAY` schedule."),
			"interval_hours":  computedInt64("The hours between runs of a `FIXED_INTERVAL` schedule."),
			"cron_expression": computedString("The cron expression of a `CRON` schedule."),
			"run_on_days": schema.SetAttribute{
				Computed: true, ElementType: types.StringType,
				Description: "The days the schedule runs on; null for every day.",
			},
		},
	}
	attrs["integration_ids"] = schema.ListAttribute{
		Computed: true, ElementType: types.StringType,
		Description: "The Pipeline whose syncs start an `ON_PIPELINE_SYNC` job.",
	}
	attrs["deferral_environment_id"] = computedString("The environment a CI or MERGE job defers to.")
	attrs["run_source_freshness"] = schema.BoolAttribute{Computed: true, Description: "Whether a DEPLOY job runs `dbt source freshness` first."}
	attrs["generate_docs_on_run"] = schema.BoolAttribute{Computed: true, Description: "Whether a DEPLOY job runs `dbt docs generate` last."}

	return schema.Schema{Description: "Reads one Transformation job with its settings.", Attributes: attrs}
}

// TransformationJobsDatasourceSchema is the schema of the hevo_transformation_jobs data source.
func TransformationJobsDatasourceSchema() schema.Schema {
	job := withID(transformationJobSummaryAttributes(), computedString("The job's id."))
	job["last_run_at"] = computedString("When the job last ran, in RFC 3339.")
	job["last_run_status"] = computedString("How the last run ended, for example `COMPLETED`.")
	job["next_run_at"] = computedString("When a `SCHEDULED` job runs next, in RFC 3339.")

	return schema.Schema{
		Description: "Lists a Transformation project's jobs, newest first, with their last and next run. Read one " +
			"with the `hevo_transformation_job` data source for its settings.",
		Attributes: map[string]schema.Attribute{
			"project_id": requiredString("The project."),
			"job_types":  optionalStrings("Keep only jobs of these types, for example `[\"DEPLOY\"]`."),
			"statuses":   optionalStrings("Keep only jobs in these statuses, for example `[\"FAILED\"]`."),
			"jobs": schema.ListNestedAttribute{
				Computed:     true,
				Description:  "The jobs.",
				NestedObject: schema.NestedAttributeObject{Attributes: job},
			},
		},
	}
}

// TransformationJobRunsDatasourceSchema is the schema of the hevo_transformation_job_runs data source.
func TransformationJobRunsDatasourceSchema() schema.Schema {
	return schema.Schema{
		Description: "Reads a Transformation job's runs, newest first.",
		Attributes: map[string]schema.Attribute{
			"job_id":     requiredString("The job, such as `hevo_transformation_job.x.id`."),
			"statuses":   optionalStrings("Keep only runs in these statuses, for example `[\"FAILED\"]`."),
			"triggers":   optionalStrings("Keep only runs started by these triggers, for example `[\"SCHEDULED\"]`."),
			"git_branch": schema.StringAttribute{Optional: true, Description: "Keep only runs of this source branch."},
			"limit": schema.Int64Attribute{
				Optional:    true,
				Description: "How many of the newest runs to read, from 1 to 1000. Defaults to 20.",
				Validators:  []validator.Int64{int64validator.Between(1, 1000)},
			},
			"runs": schema.ListNestedAttribute{
				Computed:    true,
				Description: "The runs, newest first.",
				NestedObject: schema.NestedAttributeObject{Attributes: map[string]schema.Attribute{
					"id":              computedString("The run's id."),
					"trigger":         computedString("What started the run."),
					"status":          computedString("The run's status, for example `COMPLETED` or `RUNNING`."),
					"status_reason":   computedString("Why the run failed, when it did."),
					"parent_run_id":   computedString("The run this one reran."),
					"source_branch":   computedString("The branch the run built."),
					"commit_id":       computedString("The commit the run built."),
					"pull_request_id": computedString("The pull request of a CI run."),
					"created_at":      computedString("When the run was queued, in RFC 3339."),
					"ended_at":        computedString("When the run ended, in RFC 3339."),
				}},
			},
		},
	}
}
