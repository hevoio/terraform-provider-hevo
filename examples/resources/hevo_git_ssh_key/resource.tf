# A key serves exactly one project, so a new repository gets a new key.
resource "terraform_data" "repo" {
  input = "git@bitbucket.org:acme/dbt-analytics.git"
}

resource "hevo_git_ssh_key" "analytics" {
  lifecycle {
    replace_triggered_by = [terraform_data.repo]
  }
}

# Add the key to the repository as a read-only deploy key, for example with the Bitbucket provider.
resource "bitbucket_deploy_key" "hevo" {
  workspace  = "acme"
  repository = "dbt-analytics"
  key        = hevo_git_ssh_key.analytics.public_key
  label      = "Hevo Transformations"
}
