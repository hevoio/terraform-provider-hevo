data "hevo_transformation_environment_variables" "analytics" {
  project_id = hevo_transformation_project.analytics.id
}

output "variable_keys" {
  value = data.hevo_transformation_environment_variables.analytics.variables[*].key
}
