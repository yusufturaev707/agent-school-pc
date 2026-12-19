package hwprofile

import (
	"testing"

	"github.com/yusufturaev707/agent-school-pc/pkg/protocol"
)

func TestParseCPU(t *testing.T) {
	cases := []struct {
		model, vendor string
		want          CPU
	}{
		{"Intel(R) Core(TM) i5-8400 CPU @ 2.80GHz", "GenuineIntel", CPU{"Intel", "Intel Core 8-avlod", 8, "Core i5-8400"}},
		{"Intel(R) Core(TM) i7-14700KF", "GenuineIntel", CPU{"Intel", "Intel Core 14-avlod", 14, "Core i7-14700KF"}},
		{"13th Gen Intel(R) Core(TM) i5-13400", "GenuineIntel", CPU{"Intel", "Intel Core 13-avlod", 13, "Core i5-13400"}},
		{"12th Gen Intel(R) Core(TM) i3-1215U", "GenuineIntel", CPU{"Intel", "Intel Core 12-avlod", 12, "Core i3-1215U"}},
		{"Intel(R) Core(TM) i5-1135G7 @ 2.40GHz", "GenuineIntel", CPU{"Intel", "Intel Core 11-avlod", 11, "Core i5-1135G7"}},
		{"Intel(R) Core(TM) i5-1035G1 CPU @ 1.00GHz", "GenuineIntel", CPU{"Intel", "Intel Core 10-avlod", 10, "Core i5-1035G1"}},
		{"Intel(R) Core(TM) i3-2120 CPU @ 3.30GHz", "GenuineIntel", CPU{"Intel", "Intel Core 2-avlod", 2, "Core i3-2120"}},
		{"Intel(R) Core(TM) i7-4790 CPU @ 3.60GHz", "GenuineIntel", CPU{"Intel", "Intel Core 4-avlod", 4, "Core i7-4790"}},
		{"Intel(R) Core(TM) i5 CPU 650 @ 3.20GHz", "GenuineIntel", CPU{"Intel", "Intel Core 1-avlod", 1, "Core i5 650"}},
		{"Intel(R) Core(TM) Ultra 5 125H", "GenuineIntel", CPU{"Intel", "Intel Core Ultra 1-seriya", 101, "Core Ultra 5 125H"}},
		{"Intel(R) Core(TM)2 Duo CPU E8400 @ 3.00GHz", "GenuineIntel", CPU{"Intel", "Intel Core 2", 0, "Core 2 Duo E8400"}},
		{"Intel(R) Pentium(R) CPU G4560 @ 3.50GHz", "GenuineIntel", CPU{"Intel", "Intel Pentium", -1, "Pentium G4560"}},
		{"Intel(R) Celeron(R) N4020 CPU @ 1.10GHz", "GenuineIntel", CPU{"Intel", "Intel Celeron", -1, "Celeron N4020"}},
		{"AMD Ryzen 5 3600 6-Core Processor", "AuthenticAMD", CPU{"AMD", "AMD Ryzen 3000", 3, "Ryzen 5 3600"}},
		{"AMD Ryzen 5 5600G with Radeon Graphics", "AuthenticAMD", CPU{"AMD", "AMD Ryzen 5000", 5, "Ryzen 5 5600G"}},
		{"AMD Ryzen 7 PRO 4750G with Radeon Graphics", "AuthenticAMD", CPU{"AMD", "AMD Ryzen 4000", 4, "Ryzen 7 PRO 4750G"}},
		{"AMD Ryzen 7 7840HS w/ Radeon 780M Graphics", "AuthenticAMD", CPU{"AMD", "AMD Ryzen 7000", 7, "Ryzen 7 7840HS"}},
		{"AMD Ryzen AI 9 HX 370 w/ Radeon 890M", "AuthenticAMD", CPU{"AMD", "AMD Ryzen AI", 100, "Ryzen AI 9 HX 370"}},
		{"AMD A6-9500 RADEON R5, 8 COMPUTE CORES 2C+6G", "AuthenticAMD", CPU{"AMD", "AMD A/E-seriya (APU)", -1, "A6-9500"}},
		{"AMD Athlon Silver 3050U with Radeon Graphics", "AuthenticAMD", CPU{"AMD", "AMD Athlon", -1, "Athlon Silver 3050U"}},
		{"AMD FX(tm)-8350 Eight-Core Processor", "AuthenticAMD", CPU{"AMD", "AMD FX", -1, "FX-8350"}},
		{"Apple M2", "", CPU{"Apple", "Apple M2", 2, "M2"}},
		{"", "", CPU{}},
	}
	for _, c := range cases {
		if got := ParseCPU(c.model, c.vendor); got != c.want {
			t.Errorf("ParseCPU(%q)\n  = %+v\n  kutilgan %+v", c.model, got, c.want)
		}
	}
}

func TestParseGPU(t *testing.T) {
	cases := []struct {
		model, vendor string
		want          GPU
		ok            bool
	}{
		{"NVIDIA GeForce RTX 4070", "NVIDIA", GPU{"NVIDIA GeForce RTX 4070", "NVIDIA", GPUDiscrete}, true},
		{"Intel(R) UHD Graphics 630", "Intel Corporation", GPU{"Intel UHD Graphics 630", "Intel", GPUIntegrated}, true},
		{"Intel(R) HD Graphics 4600", "Intel Corporation", GPU{"Intel HD Graphics 4600", "Intel", GPUIntegrated}, true},
		{"Intel(R) Arc(TM) A380 Graphics", "Intel Corporation", GPU{"Intel Arc A380 Graphics", "Intel", GPUDiscrete}, true},
		{"AMD Radeon(TM) Graphics", "Advanced Micro Devices, Inc.", GPU{"AMD Radeon Graphics", "AMD", GPUIntegrated}, true},
		{"Radeon RX 580 Series", "Advanced Micro Devices, Inc.", GPU{"Radeon RX 580 Series", "AMD", GPUDiscrete}, true},
		{"AMD Radeon R5 Graphics", "Advanced Micro Devices, Inc.", GPU{"AMD Radeon R5 Graphics", "AMD", GPUIntegrated}, true},
		{"AMD Radeon HD 8470D", "Advanced Micro Devices, Inc.", GPU{"AMD Radeon HD 8470D", "AMD", GPUIntegrated}, true},
		{"AMD Radeon HD 7750", "Advanced Micro Devices, Inc.", GPU{"AMD Radeon HD 7750", "AMD", GPUDiscrete}, true},
		{"UHD Graphics 620", "Intel Corporation", GPU{"UHD Graphics 620", "Intel", GPUIntegrated}, true}, // Linux lspci
		{"Microsoft Basic Display Adapter", "(Standard display types)", GPU{"Microsoft Basic Display Adapter", "Microsoft", ""}, true},
		{"Microsoft Remote Display Adapter", "Microsoft", GPU{}, false},
		{"Parsec Virtual Display Adapter", "Parsec Cloud, Inc.", GPU{}, false},
	}
	for _, c := range cases {
		got, ok := ParseGPU(c.model, c.vendor)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseGPU(%q) = %+v, %v; kutilgan %+v, %v", c.model, got, ok, c.want, c.ok)
		}
	}
}

func TestDerive(t *testing.T) {
	p := Derive([]Component{
		{Kind: protocol.HWCPU, Model: "Intel(R) Core(TM) i5-8400 CPU @ 2.80GHz", Vendor: "GenuineIntel"},
		{Kind: protocol.HWGPU, Model: "Microsoft Remote Display Adapter"},
		{Kind: protocol.HWGPU, Model: "Intel(R) UHD Graphics 630", Vendor: "Intel Corporation"},
		{Kind: protocol.HWGPU, Model: "NVIDIA GeForce GTX 1050 Ti", Vendor: "NVIDIA"},
		{Kind: protocol.HWRAM, CapacityBytes: 4 << 30, Type: "DDR4"},
		{Kind: protocol.HWRAM, CapacityBytes: 4 << 30, Type: "DDR4"},
		{Kind: protocol.HWDisk, CapacityBytes: 1_000_204_886_016, Type: protocol.DiskHDD},
		{Kind: protocol.HWDisk, CapacityBytes: 256_060_514_304, Type: protocol.DiskSSD},
		{Kind: protocol.HWCamera, Model: "HD Webcam"},
	})
	if p.CPUVendor != "Intel" || p.CPUGen != "Intel Core 8-avlod" || p.CPUModel != "Core i5-8400" {
		t.Errorf("CPU: %+v", p)
	}
	if p.GPUModel != "NVIDIA GeForce GTX 1050 Ti" || p.GPUType != GPUDiscrete {
		t.Errorf("GPU — diskret karta asosiy bo'lishi kerak: %+v", p)
	}
	if p.RAMGB == nil || *p.RAMGB != 8 || p.RAMType != "DDR4" {
		t.Errorf("RAM: %v %q", p.RAMGB, p.RAMType)
	}
	if p.DiskType != protocol.DiskSSD || p.DiskGB == nil || *p.DiskGB != 256 {
		t.Errorf("Disk — SSD asosiy (HDD'dan tez): %q %v", p.DiskType, p.DiskGB)
	}
	if p.Cameras != 1 {
		t.Errorf("kamera: %d", p.Cameras)
	}

	empty := Derive(nil)
	if empty.RAMGB != nil || empty.DiskGB != nil || empty.CPUVendor != "" {
		t.Errorf("bo'sh ro'yxat — hammasi noma'lum: %+v", empty)
	}
}
