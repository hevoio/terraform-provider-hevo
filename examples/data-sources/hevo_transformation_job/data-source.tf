data "hevo_transformation_job" "nightly" {
  id = "9"
}

output "nightly_commands" {
  value = data.hevo_transformation_job.nightly.dbt_commands
}
