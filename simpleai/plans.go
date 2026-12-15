package simpleai

// plans are the plans the mock offers. "ライト" is the plan the real service
// publishes, with the credit window from its manual
// (https://manual.sakura.ad.jp/cloud/simple-ai/01-basics.html): 1,000,000
// credits per 5-hour window. The ID is the mock's own, since the real one is
// not published; look a plan up by name as the Terraform provider does.
var plans = []Plan{
	{
		ID:   "00000000-0000-4000-8000-000000000001",
		Name: "ライト",
		CreditLimits: []CreditLimit{
			{Categories: []string{"chat", "embedding"}, WindowSeconds: 5 * 60 * 60, Credits: 1_000_000},
		},
	},
}

// defaultPlanID is the plan applied to the default workspace.
var defaultPlanID = plans[0].ID

// defaultWorkspaceName is the name of the workspace every project starts with.
const defaultWorkspaceName = "default"
