data "hevo_transformation_jobs" "failed" {
  project_id = hevo_transformation_project.analytics.id
  statuses   = ["FAILED"]
  depends_on = [hevo_transformation_job_state.nightly]
}

output "failed_jobs" {
  value = data.hevo_transformation_jobs.failed.jobs[*].name
}
