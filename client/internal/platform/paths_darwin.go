package platform

const (
	// launchd label'lari
	CollectorService = "uz.schoolagent.collector"
	GuardianService  = "uz.schoolagent.guardian"
	CollectorAccount = "_schoolagent"

	AgentBinary    = "agent"
	GuardianBinary = "guardian"
)

func defaultPaths() Paths {
	const support = "/Library/Application Support/SchoolAgent"
	return Paths{
		InstallDir: "/Library/SchoolAgent",
		DataDir:    support,
		ConfigFile: support + "/config.yaml",
		KeysDir:    support + "/keys",
		SecretsDir: support + "/secrets",
		LogDir:     "/Library/Logs/SchoolAgent",
		StateDir:   support + "/data",
		StagingDir: support + "/staging",
		RunDir:     "/var/run/school-agent",
	}
}
