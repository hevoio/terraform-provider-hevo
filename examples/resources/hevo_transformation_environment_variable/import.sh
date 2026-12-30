# <project_id>:<key>. Values are sensitive, so configuration generated for an import has none, even
# for a variable that isn't secret: enter every value in the configuration. Secret values can't be
# read back, so the first apply sends them.
terraform import hevo_transformation_environment_variable.deploy_env 3:DBT_DEPLOY_ENV
