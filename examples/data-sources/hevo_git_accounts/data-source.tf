data "hevo_git_accounts" "all" {}

output "git_accounts" {
  value = { for a in data.hevo_git_accounts.all.accounts : a.name => a.id }
}
