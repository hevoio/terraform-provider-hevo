# Runs every night at 02:30 UTC on weekdays.
resource "hevo_transformation_job" "nightly" {
  project_id           = hevo_transformation_project.analytics.id
  environment_id       = hevo_transformation_environment.prod.id
  name                 = "Nightly build"
  job_type             = "DEPLOY"
  trigger              = "SCHEDULED"
  dbt_commands         = ["dbt build"]
  run_source_freshness = true
  generate_docs_on_run = true

  schedule = {
    schedule_type = "TIME_OF_DAY"
    run_at        = "02:30"
    run_on_days   = ["MONDAY", "TUESDAY", "WEDNESDAY", "THURSDAY", "FRIDAY"]
  }
}

# Runs after each sync of a Pipeline. Hevo accepts only a running Pipeline, and a new one starts
# paused, so the job waits for hevo_pipeline_state to enable it.
resource "hevo_transformation_job" "after_sync" {
  project_id           = hevo_transformation_project.analytics.id
  environment_id       = hevo_transformation_environment.prod.id
  name                 = "Build after sync"
  job_type             = "DEPLOY"
  trigger              = "ON_PIPELINE_SYNC"
  integration_ids      = [hevo_pipeline.postgres.id]
  dbt_commands         = ["dbt run", "dbt test"]
  run_source_freshness = false
  generate_docs_on_run = false

  depends_on = [hevo_pipeline_state.postgres]
}

# Checks pull requests, building only what changed against production. state:modified+ needs a
# completed DEPLOY run in the deferral environment to compare with; until then, runs fail.
resource "hevo_transformation_job" "ci" {
  project_id              = hevo_transformation_project.analytics.id
  environment_id          = hevo_transformation_environment.staging.id
  name                    = "PR checks"
  job_type                = "CI"
  trigger                 = "ON_PULL_REQUEST"
  dbt_commands            = ["dbt build --select state:modified+"]
  deferral_environment_id = hevo_transformation_environment.prod.id
}
