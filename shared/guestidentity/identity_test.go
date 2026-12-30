package guestidentity

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"
	"testing"
)

func TestNewIndependentIdentities(t *testing.T) {
	names, ids, macs := map[string]bool{}, map[string]bool{}, map[string]bool{}
	for range 1000 {
		identity, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if err := identity.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, prefix := range []string{"cage-", "claude-", "lima-", "agent-vm-"} {
			if strings.HasPrefix(strings.ToLower(identity.Hostname), prefix) {
				t.Fatal("project prefix in guest hostname")
			}
		}
		if len(identity.Hostname) > 15 || names[identity.Hostname] || ids[identity.UUID] {
			t.Fatal("duplicate or invalid machine identity")
		}
		names[identity.Hostname], ids[identity.UUID] = true, true
		for _, value := range []string{identity.MACAddress, identity.GatewayMACAddress} {
			address, err := net.ParseMAC(value)
			if err != nil || len(address) != 6 || address[0]&3 != 2 || macs[value] {
				t.Fatal("duplicate or invalid MAC")
			}
			macs[value] = true
		}
		if len(identity.MachineID()) != 32 {
			t.Fatal("invalid systemd machine ID")
		}
		if len(identity.SystemSerial) != 12 || len(identity.BoardSerial) != 12 || len(identity.ChassisSerial) != 12 {
			t.Fatal("missing hardware serials")
		}
		data, err := json.Marshal(identity)
		if err != nil {
			t.Fatal(err)
		}
		var restored Identity
		if err := json.Unmarshal(data, &restored); err != nil || restored != *identity {
			t.Fatal("identity did not round trip")
		}
	}
}

func TestRandomnessFailureAndMACCollision(t *testing.T) {
	// Check every truncation of a deterministic valid generation, including
	// failures after the hostname has already consumed its random bytes.
	random := bytes.NewReader(make([]byte, 256))
	identity, err := generate(random)
	consumed := 256 - random.Len()
	for size := range consumed {
		if _, err := generate(bytes.NewReader(make([]byte, size))); !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			t.Fatalf("accepted short random input of %d bytes: %v", size, err)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	if err := identity.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRejectsUnsafeIdentity(t *testing.T) {
	identity, err := New()
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(*Identity){
		func(i *Identity) { i.Hostname = "bad;command" },
		func(i *Identity) { i.Hostname = strings.Repeat("a", 16) },
		func(i *Identity) { i.UUID = "not-a-uuid" },
		func(i *Identity) { i.MACAddress = "01:00:00:00:00:00" },
		func(i *Identity) { i.MACAddress = "00:00:00:00:00:00" },
		func(i *Identity) { i.GatewayMACAddress = i.MACAddress },
		func(i *Identity) { i.SystemSerial = "BAD,COMMA" },
		func(i *Identity) { i.BoardSerial = "SHORT" },
		func(i *Identity) { i.ChassisSerial = "lower1234567" },
		func(i *Identity) { i.MACAddress = "52:54:00:12:34:56" },
		func(i *Identity) { i.MACAddress = "00:50:56:12:34:56" },
		func(i *Identity) { i.MACAddress = "08:00:27:12:34:56" },
		func(i *Identity) { i.MACAddress = "00:15:5d:12:34:56" },
		func(i *Identity) { i.MACAddress = "00:16:3e:12:34:56" },
		func(i *Identity) { i.MACAddress = "00:1c:42:12:34:56" },
		func(i *Identity) { i.DiskModel = "QEMU HARDDISK" },
		func(i *Identity) { i.BatteryHealthPct = 10 },
		func(i *Identity) { i.BatteryDesignMV = 500 },
	} {
		broken := *identity
		mutate(&broken)
		if broken.Validate() == nil {
			t.Fatal("accepted invalid identity")
		}
	}
	var absent *Identity
	if absent.Validate() == nil {
		t.Fatal("accepted nil identity")
	}
}

func TestNewForOSLinuxAllVendorsAndDiversity(t *testing.T) {
	catalog, err := loadHardwareCatalog()
	if err != nil {
		t.Fatal(err)
	}
	seenVendors := map[string]bool{}
	allProfiles := append(append([]hardwareProfile(nil), catalog.computers...), catalog.motherboards...)
	for _, p := range allProfiles {
		if seenVendors[p.vendor] {
			continue
		}
		seenVendors[p.vendor] = true
		id, err := NewForOS("linux")
		if err != nil {
			t.Fatal(err)
		}
		if err := populateHardwareProfile(bytes.NewReader(bytes.Repeat([]byte{17, 42, 7, 99, 13, 5}, 64)), id, p); err != nil {
			t.Fatalf("vendor %s: populate failed: %v", p.vendor, err)
		}
		if err := id.Validate(); err != nil {
			t.Fatalf("vendor %s: Validate failed: %v", p.vendor, err)
		}
		if strings.HasPrefix(id.CPUVersion, "AMD") && !strings.Contains(id.CPUManufacturer, "Advanced Micro Devices") {
			t.Fatalf("vendor %s: CPU vendor mismatch: %s vs %s", p.vendor, id.CPUManufacturer, id.CPUVersion)
		}
		if strings.HasPrefix(id.CPUVersion, "Intel") && !strings.Contains(id.CPUManufacturer, "Intel") {
			t.Fatalf("vendor %s: CPU vendor mismatch: %s vs %s", p.vendor, id.CPUManufacturer, id.CPUVersion)
		}
	}
	if len(seenVendors) != 13 {
		t.Fatalf("expected 13 catalog vendors, got %d: %v", len(seenVendors), seenVendors)
	}

	diskModels, voltages, aslRevs, hostnames := map[string]bool{}, map[int]bool{}, map[uint32]bool{}, map[string]bool{}
	for range 200 {
		id, err := NewForOS("linux")
		if err != nil {
			t.Fatal(err)
		}
		if err := id.Validate(); err != nil {
			t.Fatalf("NewForOS(linux) invalid (%v): %+v", err, id)
		}
		if strings.ToLower(id.Hostname) != id.Hostname {
			t.Fatalf("linux hostname not lowercase: %q", id.Hostname)
		}
		for _, prefix := range []string{"desktop-", "laptop-", "cage-", "claude-", "lima-", "agent-vm-"} {
			if strings.HasPrefix(id.Hostname, prefix) {
				t.Fatalf("forbidden prefix in linux hostname: %q", id.Hostname)
			}
		}
		mac, err := net.ParseMAC(id.MACAddress)
		if err != nil || mac[0]&3 != 0 {
			t.Fatalf("expected globally unique physical OUI MAC, got %q", id.MACAddress)
		}
		diskModels[id.DiskModel] = true
		voltages[id.BatteryDesignMV] = true
		aslRevs[id.ACPIASLRev] = true
		hostnames[id.Hostname] = true
	}
	if len(diskModels) < 5 || len(voltages) < 3 || len(aslRevs) < 3 || len(hostnames) != 200 {
		t.Fatalf("insufficient diversity: disks=%d voltages=%d aslRevs=%d hostnames=%d (want 200)",
			len(diskModels), len(voltages), len(aslRevs), len(hostnames))
	}
}

func TestNewForOSLinuxARM64Strategy(t *testing.T) {
	allowedVendors := map[string]bool{}
	allowedProducts := map[string]bool{}
	for _, tmpl := range arm64OEMTemplates {
		allowedVendors[tmpl.vendor] = true
		for _, model := range tmpl.models {
			allowedProducts[model] = true
		}
	}
	allowedFirstSegments := map[string]bool{}
	for _, list := range [][]string{hostnameHandles, hostnameDistro, hostnameWords1} {
		for _, word := range list {
			allowedFirstSegments[word] = true
		}
	}
	allowedSpeeds := map[int]bool{}
	for _, speed := range arm64MemSpeeds {
		allowedSpeeds[speed] = true
	}
	allowedLocators := map[string]bool{}
	for _, loc := range arm64MemLocators {
		allowedLocators[loc] = true
	}

	for _, arch := range []string{"arm64", "aarch64"} {
		seenVendors, seenDisks, seenVoltages, seenHostnames := map[string]bool{}, map[string]bool{}, map[int]bool{}, map[string]bool{}
		for range 200 {
			id, err := NewForOSForArch("linux", arch)
			if err != nil {
				t.Fatalf("NewForOSForArch(linux, %s) failed: %v", arch, err)
			}
			if err := id.Validate(); err != nil {
				t.Fatalf("NewForOSForArch(linux, %s) invalid (%v): %+v", arch, err, id)
			}
			if strings.ToLower(id.Hostname) != id.Hostname {
				t.Fatalf("arm64 linux hostname not lowercase: %q", id.Hostname)
			}
			first, _, ok := strings.Cut(id.Hostname, "-")
			if !ok || !allowedFirstSegments[first] {
				t.Fatalf("arm64 linux hostname is not arch-neutral: %q", id.Hostname)
			}
			if id.CPUManufacturer != "" || id.CPUVersion != "" || id.CPUSocket != "" {
				t.Fatalf("arm64 identity must not fabricate x86 CPU SMBIOS fields: mfr=%q ver=%q socket=%q",
					id.CPUManufacturer, id.CPUVersion, id.CPUSocket)
			}
			if !allowedVendors[id.HardwareVendor] || !allowedProducts[id.HardwareProduct] {
				t.Fatalf("arm64 identity used non-ARM64 hardware: %q / %q", id.HardwareVendor, id.HardwareProduct)
			}
			if !allowedSpeeds[id.MemorySpeed] || !allowedLocators[id.MemoryLocator] {
				t.Fatalf("arm64 identity used non-LPDDR5X memory fields: speed=%d locator=%q", id.MemorySpeed, id.MemoryLocator)
			}
			mac, err := net.ParseMAC(id.MACAddress)
			if err != nil || mac[0]&3 != 0 {
				t.Fatalf("expected globally unique physical OUI MAC, got %q", id.MACAddress)
			}
			seenVendors[id.HardwareVendor] = true
			seenDisks[id.DiskModel] = true
			seenVoltages[id.BatteryDesignMV] = true
			seenHostnames[id.Hostname] = true
		}
		if len(seenVendors) < 5 || len(seenDisks) < 5 || len(seenVoltages) < 3 || len(seenHostnames) != 200 {
			t.Fatalf("arm64 (%s) insufficient diversity: vendors=%d disks=%d voltages=%d hostnames=%d",
				arch, len(seenVendors), len(seenDisks), len(seenVoltages), len(seenHostnames))
		}
	}

	// Verify x86_64 still populates CPU SMBIOS fields.
	x86ID, err := NewForOSForArch("linux", "amd64")
	if err != nil {
		t.Fatal(err)
	}
	if err := x86ID.Validate(); err != nil {
		t.Fatal(err)
	}
	if x86ID.CPUManufacturer == "" || x86ID.CPUVersion == "" || x86ID.CPUSocket == "" {
		t.Fatalf("amd64 identity missing expected CPU fields: %+v", x86ID)
	}
}
