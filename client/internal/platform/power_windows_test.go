package platform

import "testing"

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
