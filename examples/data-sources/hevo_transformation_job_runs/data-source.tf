data "hevo_transformation_job_runs" "recent" {
  job_id = hevo_transformation_job.nightly.id
  limit  = 5
}

output "last_run_status" {
  value = try(data.hevo_transformation_job_runs.recent.runs[0].status, "no runs yet")
}
