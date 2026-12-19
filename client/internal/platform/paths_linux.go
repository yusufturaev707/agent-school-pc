package platform

const (
	CollectorService = "school-agent"
	GuardianService  = "school-agent-guardian"
	// Collector shu tizim foydalanuvchisi ostida ishlaydi (root emas). Paket postinst yaratadi.
	CollectorAccount = "school-agent"

	AgentBinary    = "agent"
	GuardianBinary = "guardian"
)

func defaultPaths() Paths {
	return Paths{
		InstallDir: "/opt/school-agent",
		DataDir:    "/etc/school-agent",
		ConfigFile: "/etc/school-agent/config.yaml",
		KeysDir:    "/etc/school-agent/keys",
		SecretsDir: "/etc/school-agent/secrets",
		LogDir:     "/var/log/school-agent",
		StateDir:   "/var/lib/school-agent",
		StagingDir: "/var/lib/school-agent/staging",
		RunDir:     "/run/school-agent",
	}
}
