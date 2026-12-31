# A GitHub project: the account comes from the Hevo Transformations app installations that the
# API key's user can reach.
data "hevo_git_accounts" "all" {}

resource "hevo_transformation_project" "analytics" {
  name         = "Analytics"
  git_provider = "github"
  repo_url     = "https://github.com/acme/dbt-analytics"
  account_id   = one([for a in data.hevo_git_accounts.all.accounts : a.id if a.name == "acme"])
}

# A Git Clone project reads the repository over SSH with a hevo_git_ssh_key.
resource "hevo_transformation_project" "marketing" {
  name                 = "Marketing"
  git_provider         = "git_clone"
  repo_url             = terraform_data.repo.output
  account_id           = hevo_git_ssh_key.analytics.id
  project_subdirectory = "dbt"

  # The key must be on the repository before Hevo checks access.
  depends_on = [bitbucket_deploy_key.hevo]
}
