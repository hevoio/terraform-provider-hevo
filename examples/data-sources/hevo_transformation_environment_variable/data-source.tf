data "hevo_transformation_environment_variable" "deploy_env" {
  project_id = hevo_transformation_project.analytics.id
  key        = "DBT_DEPLOY_ENV"
}
