package install

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc/mgr"

	"github.com/yusufturaev707/agent-school-pc/internal/agent/platform"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/svcctl"
	"github.com/yusufturaev707/agent-school-pc/internal/agent/update"
)

// Install — ikkala xizmatni yaratadi/yangilaydi, himoyani qo'llaydi va ishga tushiradi.
// Installer fayllarni oldindan joylashtirgan bo'lishi kerak:
//
//	{InstallDir}\guardian.exe
//	{InstallDir}\versions\{agentVersion}\agent.exe
func Install(paths platform.Paths, agentVersion string) error {
	if !platform.IsAdmin() {
		return ErrNotAdmin
	}
	guardianExe := filepath.Join(paths.InstallDir, platform.GuardianBinary)
	agentExe := filepath.Join(paths.VersionsDir(), agentVersion, platform.AgentBinary)
	for _, f := range []string{guardianExe, agentExe} {
		if _, err := os.Stat(f); err != nil {
			return fmt.Errorf("fayl topilmadi: %s", f)
		}
	}
	if err := paths.EnsureDirs(); err != nil {
		return err
	}
	current, err := writeInitialState(paths, agentVersion)
	if err != nil {
		return err
	}

	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	// 1) Guardian — LocalSystem
	guardian, err := ensureService(m, platform.GuardianService, `"`+guardianExe+`" service`, mgr.Config{
		DisplayName:      "School Device Agent - Guardian",
		Description:      "Maktab kompyuteri nazorat agentining himoya va yangilash xizmati.",
		StartType:        mgr.StartAutomatic,
		ServiceStartName: "LocalSystem",
	})
	if err != nil {
		return fmt.Errorf("guardian xizmati: %w", err)
	}
	defer guardian.Close()

	// 2) Collector — NT SERVICE\SchoolAgent virtual account (administrator emas)
	collector, err := ensureService(m, platform.CollectorService, update.CollectorCommandLine(paths, current), mgr.Config{
		DisplayName:      "School Device Agent",
		Description:      "Maktab kompyuteri nazorat agenti: inventar, yoqilish/o'chirish va dasturlardan foydalanish statistikasi.",
		StartType:        mgr.StartAutomatic,
		ServiceStartName: platform.CollectorAccount,
		SidType:          windows.SERVICE_SID_TYPE_UNRESTRICTED,
	})
	if err != nil {
		return fmt.Errorf("collector xizmati: %w", err)
	}
	defer collector.Close()

	// 3) Auto restart (spec 10.2): 5s -> 30s -> 60s, hisoblagich 24 soatda nollanadi
	for _, s := range []*mgr.Service{guardian, collector} {
		actions := []mgr.RecoveryAction{
			{Type: mgr.ServiceRestart, Delay: 5 * time.Second},
			{Type: mgr.ServiceRestart, Delay: 30 * time.Second},
			{Type: mgr.ServiceRestart, Delay: 60 * time.Second},
		}
		if err := s.SetRecoveryActions(actions, uint32((24 * time.Hour).Seconds())); err != nil {
			return fmt.Errorf("recovery: %w", err)
		}
		if err := s.SetRecoveryActionsOnNonCrashFailures(true); err != nil {
			return fmt.Errorf("recovery (non-crash): %w", err)
		}
	}

	// 4) Collector: keraksiz privilegiyalarni olib tashlash + PreShutdown uchun vaqt
	if err := setRequiredPrivileges(collector.Handle, "SeChangeNotifyPrivilege"); err != nil {
		return fmt.Errorf("required privileges: %w", err)
	}
	if err := setPreshutdownTimeout(collector.Handle, 15000); err != nil {
		return fmt.Errorf("preshutdown timeout: %w", err)
	}

	// 5) Fayl va xizmat himoyasi
	if err := ApplyProtection(paths); err != nil {
		return fmt.Errorf("himoya: %w", err)
	}

	// 6) Ishga tushirish
	if err := svcctl.Start(platform.GuardianService); err != nil {
		return fmt.Errorf("guardian start: %w", err)
	}
	if err := svcctl.Start(platform.CollectorService); err != nil {
		return fmt.Errorf("collector start: %w", err)
	}
	return nil
}

func ensureService(m *mgr.Mgr, name, cmdline string, cfg mgr.Config) (*mgr.Service, error) {
	s, err := m.OpenService(name)
	if err == nil {
		old, err := s.Config()
		if err != nil {
			s.Close()
			return nil, err
		}
		cfg.BinaryPathName = cmdline
		cfg.ServiceType = old.ServiceType
		cfg.ErrorControl = old.ErrorControl
		return s, s.UpdateConfig(cfg)
	}
	// CreateService exe yo'lini o'zi qo'shtirnoqqa oladi — keyin to'liq qatorni o'rnatamiz
	s, err = m.CreateService(name, os.Args[0], cfg)
	if err != nil {
		return nil, err
	}
	created, err := s.Config() // SCM to'ldirgan standart qiymatlar (ServiceType va h.k.) bilan
	if err != nil {
		s.Close()
		return nil, err
	}
	created.BinaryPathName = cmdline
	if err := s.UpdateConfig(created); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// ---------------------------------------------------------------- himoya (ACL / DACL)

// SDDL huquqlari:
//
//	FA       — to'liq (full access)
//	0x1200a9 — o'qish + ishga tushirish (read & execute)
//	0x1301bf — o'zgartirish (modify: o'qish, yozish, o'chirish)
//	OICI     — ichidagi papka va fayllarga meros o'tadi
//	D:PAI    — meros olinmaydigan (protected) DACL: yuqori papkaning huquqlari ta'sir qilmaydi
const (
	readExec = "0x1200a9"
	modify   = "0x1301bf"
)

// ApplyProtection — fayl ACL va xizmat DACL'larini (qayta) qo'llaydi.
func ApplyProtection(paths platform.Paths) error {
	collector, err := collectorSID()
	if err != nil {
		return err
	}
	var errs []error
	acl := func(path, sddl string) {
		if _, err := os.Stat(path); err == nil {
			errs = append(errs, setFileDACL(path, sddl))
		}
	}

	// Binary'lar: faqat SYSTEM/Administrators yozadi. Foydalanuvchilar faqat ishga tushiradi
	// (Helper ular nomidan ishlaydi). Collector ham o'z faylini o'zgartira OLMAYDI.
	acl(paths.InstallDir, fmt.Sprintf("D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;%s;;;BU)(A;OICI;%s;;;%s)",
		readExec, readExec, collector))
	// Ma'lumotlar (config, log, bufer, staging): Collector o'zgartira oladi; oddiy foydalanuvchi
	// umuman kira olmaydi (config'ni o'qiy ham olmaydi, log'ga yoza olmaydi).
	acl(paths.DataDir, fmt.Sprintf("D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;%s;;;%s)", modify, collector))
	// Kalitlar va maxfiy ma'lumotlar: Collector faqat o'qiydi.
	for _, dir := range []string{paths.KeysDir, paths.SecretsDir} {
		acl(dir, fmt.Sprintf("D:PAI(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)(A;OICI;%s;;;%s)", readExec, collector))
	}

	// Xizmat DACL: oddiy foydalanuvchi faqat holatni ko'radi (CC LC SW LO CR RC).
	// STOP (WP), PAUSE (DT), CHANGE_CONFIG (DC), DELETE (SD) — faqat SYSTEM va Administrators.
	const base = "D:(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)" +
		"(A;;CCLCSWLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;SU)(A;;CCLCSWLOCRRC;;;AU)"
	errs = append(errs, setServiceDACL(platform.CollectorService, base))
	// Collector Guardian'ni ishga tushira oladi (RP) — bir-birini kuzatish uchun (spec 10.2)
	errs = append(errs, setServiceDACL(platform.GuardianService, base+fmt.Sprintf("(A;;CCLCSWRPLOCRRC;;;%s)", collector)))

	return errors.Join(errs...)
}

func collectorSID() (string, error) {
	sid, _, _, err := windows.LookupSID("", platform.CollectorAccount)
	if err != nil {
		return "", fmt.Errorf("%s SID topilmadi (xizmat o'rnatilganmi?): %w", platform.CollectorAccount, err)
	}
	return sid.String(), nil
}

func setFileDACL(path, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

func setServiceDACL(name, sddl string) error {
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return err
	}
	dacl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	return windows.SetNamedSecurityInfo(name, windows.SE_SERVICE, windows.DACL_SECURITY_INFORMATION, nil, nil, dacl, nil)
}

// setRequiredPrivileges — xizmat tokenida FAQAT shu privilegiyalar qoladi (qolganlari olib tashlanadi).
func setRequiredPrivileges(h windows.Handle, privileges ...string) error {
	var multiSZ []uint16
	for _, p := range privileges {
		multiSZ = append(multiSZ, utf16.Encode([]rune(p))...)
		multiSZ = append(multiSZ, 0)
	}
	multiSZ = append(multiSZ, 0)
	info := struct{ privileges *uint16 }{&multiSZ[0]}
	return windows.ChangeServiceConfig2(h, windows.SERVICE_CONFIG_REQUIRED_PRIVILEGES_INFO, (*byte)(unsafe.Pointer(&info)))
}

func setPreshutdownTimeout(h windows.Handle, ms uint32) error {
	info := struct{ timeout uint32 }{ms}
	return windows.ChangeServiceConfig2(h, windows.SERVICE_CONFIG_PRESHUTDOWN_INFO, (*byte)(unsafe.Pointer(&info)))
}

// ---------------------------------------------------------------- olib tashlash

// Teardown — xizmatlarni to'xtatib o'chiradi, himoyani oladi va ma'lumotlarni tozalaydi.
// Binary'larni Inno Setup uninstaller o'zi o'chiradi.
func Teardown(paths platform.Paths) error {
	if !platform.IsAdmin() {
		return ErrNotAdmin
	}
	var errs []error
	m, err := mgr.Connect()
	if err != nil {
		return err
	}
	defer m.Disconnect()

	// Avval Guardian (aks holda u Collector'ni qayta ishga tushiradi)
	for _, name := range []string{platform.GuardianService, platform.CollectorService} {
		_ = svcctl.Stop(name, 20*time.Second)
		if s, err := m.OpenService(name); err == nil {
			errs = append(errs, s.Delete())
			s.Close()
		}
	}

	// Xizmatlar yo'q — Guardian Helper'larni endi qayta ishga tushirmaydi
	StopHelpers(paths.InstallDir)

	// Himoyani olib, administratorlarga to'liq huquq beramiz — o'chirish mumkin bo'lsin
	const open = "D:(A;OICI;FA;;;SY)(A;OICI;FA;;;BA)"
	for _, dir := range []string{paths.DataDir, paths.InstallDir} {
		if _, err := os.Stat(dir); err == nil {
			errs = append(errs, setFileDACL(dir, open))
		}
	}
	errs = append(errs, os.RemoveAll(paths.DataDir))
	return errors.Join(errs...)
}

// StopHelpers — foydalanuvchi sessiyalaridagi Helper'larni (agent.exe --helper) to'xtatadi.
// Aks holda ular logoff'gacha ishlab, versions\...\agent.exe ni band qilib turadi va
// uninstaller o'rnatish papkasini to'liq o'chira olmaydi. Helper'lar boshqa foydalanuvchi
// nomidan ishlaydi: ularni ochish uchun administratorning SeDebugPrivilege'i yoqiladi.
//
// Imkon qadar ishlaydi va xato qaytarmaydi: boshqa dasturning "agent.exe"si ochilmasa ham,
// Helper to'xtamasa ham o'chirish davom etadi (eng yomoni — fayl qayta yuklashgacha qoladi).
// To'xtatilgan Helper'lar soni qaytariladi.
func StopHelpers(installDir string) int {
	_ = enablePrivilege("SeDebugPrivilege")
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0
	}
	defer windows.CloseHandle(snap)

	self := uint32(os.Getpid())
	stopped := 0
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &e); err == nil; err = windows.Process32Next(snap, &e) {
		if e.ProcessID == self || !strings.EqualFold(windows.UTF16ToString(e.ExeFile[:]), platform.AgentBinary) {
			continue
		}
		h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE|windows.SYNCHRONIZE, false, e.ProcessID)
		if err != nil {
			continue
		}
		if insideDir(processImage(h), installDir) && windows.TerminateProcess(h, 0) == nil {
			_, _ = windows.WaitForSingleObject(h, 5000) // fayl qulfi bo'shashini kutamiz
			stopped++
		}
		windows.CloseHandle(h)
	}
	return stopped
}

func processImage(h windows.Handle) string {
	buf := make([]uint16, windows.MAX_LONG_PATH)
	n := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &n); err != nil {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}

// insideDir — path dir ichidami (Windows'da katta-kichik harf farqsiz).
func insideDir(path, dir string) bool {
	if path == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func enablePrivilege(name string) error {
	var tok windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	var luid windows.LUID
	if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), &luid); err != nil {
		return err
	}
	tp := windows.Tokenprivileges{PrivilegeCount: 1}
	tp.Privileges[0] = windows.LUIDAndAttributes{Luid: luid, Attributes: windows.SE_PRIVILEGE_ENABLED}
	return windows.AdjustTokenPrivileges(tok, false, &tp, 0, nil, nil)
}

// PrepareUpgrade — installer ustidan o'rnatishdan (yangilashdan) oldin chaqiradi: xizmatlar va
// Helper'lar to'xtatiladi, shunda installer band bo'lmagan fayllarni almashtira oladi.
// Keyin "guardian install" xizmatlarni yangilab, qayta ishga tushiradi.
func PrepareUpgrade(paths platform.Paths) error {
	if !platform.IsAdmin() {
		return ErrNotAdmin
	}
	var errs []error
	// Avval Guardian (aks holda watchdog Collector'ni qayta ishga tushiradi)
	for _, name := range []string{platform.GuardianService, platform.CollectorService} {
		if err := svcctl.Stop(name, 30*time.Second); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
	}
	StopHelpers(paths.InstallDir)
	return errors.Join(errs...)
}
