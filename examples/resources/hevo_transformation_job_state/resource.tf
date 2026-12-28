resource "hevo_transformation_job_state" "nightly" {
  job_id = hevo_transformation_job.nightly.id
  paused = false
}
