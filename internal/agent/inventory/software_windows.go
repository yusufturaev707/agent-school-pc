package inventory

import (
	"context"
	"strings"

	"golang.org/x/sys/windows/registry"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

const uninstallPath = `Software\Microsoft\Windows\CurrentVersion\Uninstall`

// collectSoftware — HKLM Uninstall kalitlari (64-bit va 32-bit).
func collectSoftware(_ context.Context) ([]Software, error) {
	var list []Software
	for _, path := range []string{uninstallPath, `Software\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`} {
		list = append(list, readUninstallKey(registry.LOCAL_MACHINE, path, protocol.SoftwareMachine)...)
	}
	return list, nil
}

// collectUserSoftware — har bir yuklangan foydalanuvchi profili (HKEY_USERS\<SID>).
// O'quvchilar ko'pincha o'yinlarni aynan shu yerga (admin huquqisiz) o'rnatadi.
func collectUserSoftware(_ context.Context) ([]Software, error) {
	users, err := registry.USERS.ReadSubKeyNames(-1)
	if err != nil {
		return nil, err
	}
	var list []Software
	for _, sid := range users {
		// Faqat haqiqiy foydalanuvchilar (S-1-5-21-...), "_Classes" kalitlarisiz
		if !strings.HasPrefix(sid, "S-1-5-21-") || strings.HasSuffix(sid, "_Classes") {
			continue
		}
		list = append(list, readUninstallKey(registry.USERS, sid+`\`+uninstallPath, protocol.SoftwareUser)...)
	}
	return list, nil
}

func readUninstallKey(root registry.Key, path, scope string) []Software {
	k, err := registry.OpenKey(root, path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()

	names, _ := k.ReadSubKeyNames(-1)
	var list []Software
	for _, name := range names {
		sub, err := registry.OpenKey(k, name, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		display, _, _ := sub.GetStringValue("DisplayName")
		sysComponent, _, _ := sub.GetIntegerValue("SystemComponent")
		parent, _, _ := sub.GetStringValue("ParentKeyName") // Windows update'lari va qism-paketlar
		if display != "" && sysComponent != 1 && parent == "" {
			version, _, _ := sub.GetStringValue("DisplayVersion")
			publisher, _, _ := sub.GetStringValue("Publisher")
			installed, _, _ := sub.GetStringValue("InstallDate")
			icon, _, _ := sub.GetStringValue("DisplayIcon")
			location, _, _ := sub.GetStringValue("InstallLocation")
			sizeKB, _, _ := sub.GetIntegerValue("EstimatedSize") // KB (DWORD)
			list = append(list, Software{
				Name: display, Version: version, Publisher: publisher, InstalledOn: installed,
				SizeBytes: sizeKB * 1024, Location: strings.TrimRight(strings.TrimSpace(location), `\`), Scope: scope,
				IconKey: protocol.IconKeyFor(display, icon), IconSrc: strings.TrimSpace(icon),
			})
		}
		sub.Close()
	}
	return list
}
