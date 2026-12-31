---
page_title: "Managing Transformations"
subcategory: ""
description: |-
  Manage dbt projects, environments, variables and jobs in Hevo Transformations with Terraform.
---

# Managing Transformations

Hevo Transformations runs dbt projects from your Git repository against your Hevo Destinations.
With this provider you can manage the whole setup as code:

| Resource | What it is |
|---|---|
| `hevo_transformation_project` | A dbt project in a Git repository |
| `hevo_git_ssh_key` | The SSH key a Git Clone project reads its repository with |
| `hevo_transformation_environment` | The Destination, schema and branch a project's runs build into and from |
| `hevo_transformation_environment_variable` | A dbt variable, with a project default and per-environment values |
| `hevo_transformation_job` | dbt commands that run on a schedule, after a Pipeline syncs, on pull requests or merges |
| `hevo_transformation_job_state` | Whether a job's trigger is on or paused |

Running a job now, rerunning or cancelling a run, and reading logs and artifacts are actions, not
settings, so they stay in the Hevo UI and the API.

## Who Terraform acts as

An API key belongs to the user who created it and to one team. Everything Terraform creates shows
that user as `created_by`, and Terraform can do only what that user's role allows. If the user
leaves the team or the key is revoked, every Terraform call fails with `401`.

For automation, create a dedicated user (for example `terraform@acme.com`) with the role it needs,
create its API key, and keep the key in your CI secrets as `HEVO_ACCESS_KEY` and `HEVO_SECRET_KEY`.

## A GitHub project

Install the Hevo Transformations app on your GitHub account or organization from the Hevo UI
first; this is a one-time step in the browser. The API key's user must also have linked GitHub in
Hevo. The `hevo_git_accounts` data source then lists the accounts you can use.

```terraform
data "hevo_git_accounts" "all" {}

resource "hevo_transformation_project" "analytics" {
  name         = "Analytics"
  git_provider = "github"
  repo_url     = "https://github.com/acme/dbt-analytics"
  account_id   = one([for a in data.hevo_git_accounts.all.accounts : a.id if a.name == "acme"])
}

resource "hevo_transformation_environment" "prod" {
  project_id     = hevo_transformation_project.analytics.id
  name           = "Prod"
  type           = "PRODUCTION"
  default_schema = "analytics"
  destination_id = hevo_destination.snowflake.id
}

resource "hevo_transformation_environment_variable" "deploy_env" {
  project_id            = hevo_transformation_project.analytics.id
  key                   = "DBT_DEPLOY_ENV"
  project_default_value = "dev"
  environment_values    = { (hevo_transformation_environment.prod.id) = "prod" }
}

# A job runs only after a running Pipeline. A new Pipeline starts paused: select its objects,
# then enable it.
resource "hevo_pipeline_objects" "postgres" {
  pipeline_id = hevo_pipeline.postgres.id
  select      = "listed"
  objects     = { "shop.public.orders" = {} }
}

resource "hevo_pipeline_state" "postgres" {
  pipeline_id = hevo_pipeline.postgres.id
  paused      = false
  depends_on  = [hevo_pipeline_objects.postgres]
}

# Runs after each sync of the Postgres Pipeline.
resource "hevo_transformation_job" "after_sync" {
  project_id           = hevo_transformation_project.analytics.id
  environment_id       = hevo_transformation_environment.prod.id
  name                 = "Build after sync"
  job_type             = "DEPLOY"
  trigger              = "ON_PIPELINE_SYNC"
  integration_ids      = [hevo_pipeline.postgres.id]
  dbt_commands         = ["dbt build"]
  run_source_freshness = false
  generate_docs_on_run = true

  # Hevo rejects a Pipeline that isn't running.
  depends_on = [hevo_pipeline_state.postgres]
}

resource "hevo_transformation_job_state" "after_sync" {
  job_id = hevo_transformation_job.after_sync.id
  paused = false
}
```

## A Bitbucket or other Git Clone project

A Git Clone project reads its repository over SSH. Create a `hevo_git_ssh_key`, add its public key
to the repository as a read-only deploy key, and pass the key as the project's `account_id`. The
host must be one Hevo can reach; ask Hevo support if yours isn't.

A key serves exactly one project and is deleted with it. Tie the key to the repository with
`replace_triggered_by`, so a new repository gets a new key:

```terraform
resource "terraform_data" "repo" {
  input = "git@bitbucket.org:acme/dbt-analytics.git"
}

resource "hevo_git_ssh_key" "analytics" {
  lifecycle {
    replace_triggered_by = [terraform_data.repo]
  }
}

resource "bitbucket_deploy_key" "hevo" {
  workspace  = "acme"
  repository = "dbt-analytics"
  key        = hevo_git_ssh_key.analytics.public_key
  label      = "Hevo Transformations"
}

resource "hevo_transformation_project" "analytics" {
  name         = "Analytics"
  git_provider = "git_clone"
  repo_url     = terraform_data.repo.output
  account_id   = hevo_git_ssh_key.analytics.id

  # The key must be on the repository before Hevo checks access.
  depends_on = [bitbucket_deploy_key.hevo]
}
```

Git Clone projects run `DEPLOY` jobs only.

## Things to know

- **`dbt deps` runs first.** Hevo runs `dbt deps` before every job's commands, so leave it out of
  `dbt_commands`.
- **Jobs settle in the background.** Hevo sets up a job's schedule, webhook or Pipeline trigger
  after the API answers. The provider waits until the job is `ACTIVE`, and fails the apply with
  Hevo's reason if it ends `FAILED`. The job is still recorded, marked tainted, so the next apply
  replaces it.
- **Secrets are write-only.** Hevo masks the values of `DBT_ENV_SECRET_` variables, so the provider
  keeps the values you set and can't see them changed in the Hevo UI. Pass them in from variables
  declared `sensitive = true`, and keep your state encrypted.
- **Deferral needs a completed run.** A CI or MERGE job with `deferral_environment_id` compares
  against the latest completed `DEPLOY` run in that environment. Until there is one, Hevo runs
  without deferral, and commands with a `state:` selector, such as `state:modified+`, fail. Run a
  `DEPLOY` job there first.
- **Updates replace the whole object.** A setting you remove from a job or environment is cleared
  in Hevo, not left as it was.
- **Replacing a project.** Changing a project's `git_provider`, `repo_url` or `account_id` creates a
  new project and deletes the old one with its environments, variables and jobs. Terraform deletes
  the old project first, so if Hevo then rejects the new `repo_url` (for example, an SSH URL with
  `github`, or an HTTPS URL with `git_clone`), the apply fails with the old project already gone. The old project's
  environments keep their `default_schema` for a short while as Hevo finishes deleting them, so
  creating new environments with the same schema can fail until then; apply again once it has.
- **Read lists after changes.** List data sources such as `hevo_transformation_jobs` read when the
  plan runs. Add `depends_on` on the resources they should reflect.

## Import

| Resource | Import id |
|---|---|
| `hevo_transformation_project` | `<project_id>` |
| `hevo_git_ssh_key` | `<key_id>` |
| `hevo_transformation_environment` | `<project_id>:<environment_id>` |
| `hevo_transformation_environment_variable` | `<project_id>:<key>` |
| `hevo_transformation_job` | `<job_id>` |
| `hevo_transformation_job_state` | `<job_id>` |

Variable values are sensitive, so configuration generated with `-generate-config-out` leaves
them out, even for variables that aren't secret. Enter every imported variable's values in the
generated file. Secret values can't be read back, so the first apply sends them.
