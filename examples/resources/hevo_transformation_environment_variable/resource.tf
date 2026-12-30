resource "hevo_transformation_environment_variable" "deploy_env" {
  project_id            = hevo_transformation_project.analytics.id
  key                   = "DBT_DEPLOY_ENV"
  project_default_value = "dev"
  environment_values = {
    (hevo_transformation_environment.prod.id) = "prod"
  }
}

# A DBT_ENV_SECRET_ variable: Hevo masks its values, so pass them in from a sensitive variable.
resource "hevo_transformation_environment_variable" "api_token" {
  project_id = hevo_transformation_project.analytics.id
  key        = "DBT_ENV_SECRET_API_TOKEN"
  environment_values = {
    (hevo_transformation_environment.prod.id) = var.api_token
  }
}
