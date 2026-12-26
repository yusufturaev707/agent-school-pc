package platform

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Haqiqiy Windows 11 jurnalidan olingan Kernel-Boot/27 yozuvi.
const sampleBootEvent = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='Microsoft-Windows-Kernel-Boot' Guid='{15ca44ff-4d7a-4baa-bba5-0998955e531e}'/><EventID>27</EventID><Version>1</Version><Level>4</Level><Task>33</Task><Opcode>0</Opcode><Keywords>0x8000000000000000</Keywords><TimeCreated SystemTime='2026-12-10T06:33:27.2359625Z'/><EventRecordID>35580</EventRecordID><Correlation/><Execution ProcessID='4' ThreadID='2792'/><Channel>System</Channel><Computer>PC</Computer><Security/></System><EventData><Data Name='BootType'>1</Data><Data Name='LoadOptions'></Data></EventData></Event>`

func TestParseBootType(t *testing.T) {
	n, ok, err := parseBootType(sampleBootEvent)
	if err != nil || !ok || n != bootTypeFastStartup {
		t.Fatalf("BootType=1 kutilgan edi, keldi n=%d ok=%v err=%v", n, ok, err)
	}
	if _, ok, err := parseBootType(`<Event><EventData><Data Name='X'>1</Data></EventData></Event>`); ok || err == nil {
		t.Fatal("BootType yo'q bo'lsa xato qaytishi kerak")
	}
}

// Haqiqiy "Shut down" yozuvi (rus tilidagi Windows): matn tilga bog'liq, EventID esa yo'q.
const sampleShutdownEvent = `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><Provider Name='User32' Guid='{b0aa8734-56f7-41cc-b2f4-de228e98b946}' EventSourceName='User32'/><EventID Qualifiers='32768'>1074</EventID><TimeCreated SystemTime='2026-11-28T17:45:15.1360000Z'/><Channel>System</Channel></System><EventData><Data Name='param5'>Выключение питания</Data></EventData></Event>`

func TestParseEventID(t *testing.T) {
	if id, err := parseEventID(sampleShutdownEvent); err != nil || id != eventShutdownRequested {
		t.Fatalf("1074 kutilgan edi, keldi %d (%v)", id, err)
	}
}

// So'rov shu kompyuterning haqiqiy jurnalida ishlaydimi: eng yangi 1074/1075 yozuvi atrofida
// javob wevtutil bilan bir xil bo'lishi, kelajakda esa hech narsa topilmasligi kerak.
func TestShutdownRequestedOnRealLog(t *testing.T) {
	if ok, err := ShutdownRequested(time.Now().Add(time.Hour), time.Now().Add(2*time.Hour)); err != nil || ok {
		t.Fatalf("kelajakdagi oraliq: ok=%v err=%v", ok, err)
	}
	out, err := exec.Command("wevtutil", "qe", "System", "/c:1", "/rd:true", "/f:xml",
		"/q:*[System[Provider[@Name='User32'] and (EventID=1074 or EventID=1075)]]").Output()
	_, after, found := strings.Cut(string(out), "SystemTime='")
	if err != nil || !found {
		t.Skip("bu kompyuter jurnalida o'chirish yozuvi yo'q")
	}
	stamp, _, _ := strings.Cut(after, "'")
	at, err := time.Parse(time.RFC3339Nano, stamp)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Contains(string(out), ">1074</EventID>")
	if ok, err := ShutdownRequested(at.Add(-time.Second), at.Add(time.Second)); err != nil || ok != want {
		t.Fatalf("%v atrofida: ok=%v (kutilgan %v) err=%v", at, ok, want, err)
	}
}
