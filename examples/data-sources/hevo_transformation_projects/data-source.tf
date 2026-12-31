data "hevo_transformation_projects" "all" {}

output "project_ids" {
  value = { for p in data.hevo_transformation_projects.all.projects : p.name => p.id }
}
