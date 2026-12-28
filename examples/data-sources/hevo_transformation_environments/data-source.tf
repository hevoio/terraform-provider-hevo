data "hevo_transformation_environments" "analytics" {
  project_id = hevo_transformation_project.analytics.id
}

output "production_environment_id" {
  value = one([for e in data.hevo_transformation_environments.analytics.environments : e.id if e.type == "PRODUCTION"])
}
