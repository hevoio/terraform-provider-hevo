data "hevo_transformation_environment_variable" "target" {
  project_id = hevo_transformation_project.analytics.id
  key        = "DBT_TARGET"
}
