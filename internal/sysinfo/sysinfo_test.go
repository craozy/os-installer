package sysinfo

import "testing"

func TestParseLsblk(t *testing.T) {
	disks, err := ParseLsblk(demoLsblk)
	if err != nil {
		t.Fatal(err)
	}
	if len(disks) != 2 {
		t.Fatalf("esperaba 2 discos, hay %d", len(disks))
	}
	nvme := disks[0]
	if !nvme.HasWindows {
		t.Error("nvme0n1 debería tener Windows")
	}
	if p := nvme.Parts[0]; !p.IsESP || !p.IsWindows {
		t.Errorf("p1 debería ser la EFI de Windows: %+v", p)
	}
	if nvme.Parts[2].FS != "ntfs" {
		t.Errorf("p3 debería ser ntfs, es %q", nvme.Parts[2].FS)
	}
	if nvme.FreeBytes < 190*gib {
		t.Errorf("esperaba ~199 GB libres, hay %s", HumanSize(nvme.FreeBytes))
	}
	if disks[1].Kind() != "HDD" {
		t.Error("sda debería ser HDD")
	}
	if got := PartPath("/dev/nvme0n1", 5); got != "/dev/nvme0n1p5" {
		t.Errorf("PartPath nvme = %s", got)
	}
	if got := PartPath("/dev/sda", 1); got != "/dev/sda1" {
		t.Errorf("PartPath sda = %s", got)
	}
}
