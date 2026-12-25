package sysinfo

import (
	"reflect"
	"testing"
)

func fixture(t *testing.T) {
	t.Helper()
	Root = "testdata/root"
	t.Cleanup(func() { Root = "" })
}

func TestFirmwareFixture(t *testing.T) {
	fixture(t)
	var fw Firmware
	firmware(&fw)
	want := Firmware{Vendor: "LENOVO", Product: "20XWCTO1WW", Version: "ThinkPad X1 Carbon Gen 9", Chassis: "Notebook", BoardVendor: "LENOVO",
		BIOSVendor: "LENOVO", BIOSVersion: "N32ET86W (1.62 )", BIOSDate: "07/12/2023", BootMode: "UEFI 64-bit", SecureBoot: "on", TPM: "2.0",
		Cmdline: "BOOT_IMAGE=/vmlinuz-linux root=UUID=0000 rw quiet"}
	if fw != want {
		t.Fatalf("got  %+v\nwant %+v", fw, want)
	}
}

func TestHardwareFixture(t *testing.T) {
	fixture(t)
	if g := gpus(); !reflect.DeepEqual(g, []GPU{{Vendor: "Intel", VendorID: "0x8086", DeviceID: "0x9a49", Driver: "i915", Slot: "00:02.0"}}) {
		t.Errorf("gpus %+v", g)
	}
	if d := displays(); !reflect.DeepEqual(d, []Display{{Connector: "HDMI-A-1", Mode: "1920x1080"}}) {
		t.Errorf("displays %+v", d)
	}
	want := []Drive{{Name: "nvme0n1", Model: "WDC PC SN730 SDBQNTY-1T00", Size: 1953525168 * 512, Kind: "NVMe"},
		{Name: "sda", Model: "ST4000DM004", Size: 7814037168 * 512, Kind: "HDD"}}
	if d := drives(); !reflect.DeepEqual(d, want) {
		t.Errorf("drives %+v", d)
	}
	if b := batteries(); !reflect.DeepEqual(b, []Battery{{Name: "BAT0", Model: "5B10W13975", Capacity: 76, Status: "Charging", Health: 79}}) {
		t.Errorf("batteries %+v", b)
	}
	want2 := []Sensor{{Chip: "coretemp", Label: "Package id 0", Celsius: 52}, {Chip: "coretemp", Celsius: 48.5},
		{Chip: "nvme", Label: "Composite", Celsius: 35}, {Chip: "nvme#2", Celsius: 37}}
	if s := sensors(); !reflect.DeepEqual(s, want2) {
		t.Errorf("sensors %+v", s)
	}
}

func TestMergeProbes(t *testing.T) {
	i := &Info{Hardware: Hardware{GPUs: []GPU{{Vendor: "Intel", Slot: "00:02.0"}}}}
	i.Merge(Probes{GPUNames: map[string]string{"00:02.0": "Iris Xe"}, ShellVersion: "5.9", Packages: []PkgSet{{Manager: "pacman", Count: 3}}})
	if i.Hardware.GPUs[0].Label() != "Intel Iris Xe" || i.Software.ShellVersion != "5.9" || i.PackageLine() != "3 (pacman)" {
		t.Fatalf("got %+v", i)
	}
}
