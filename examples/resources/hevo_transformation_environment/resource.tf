resource "hevo_transformation_environment" "prod" {
  project_id     = hevo_transformation_project.analytics.id
  name           = "Prod"
  type           = "PRODUCTION"
  default_schema = "analytics"
  destination_id = hevo_destination.snowflake.id
}

resource "hevo_transformation_environment" "staging" {
  project_id         = hevo_transformation_project.analytics.id
  name               = "Staging"
  type               = "STAGING"
  default_schema     = "analytics_staging"
  destination_id     = hevo_destination.snowflake.id
  use_custom_branch  = true
  custom_branch_name = "staging"
}
