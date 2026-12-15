# The plan ID is the mock's own, so look the plan up by name.
data "sakura_simple_ai_plan" "light" {
  name = "ライト"
}

resource "sakura_simple_ai_workspace" "test" {
  name    = "sakumock-tf-simpleai"
  plan_id = data.sakura_simple_ai_plan.light.id
}

# The workspace every project starts with.
data "sakura_simple_ai_workspace" "default" {
  name = "default"
}
