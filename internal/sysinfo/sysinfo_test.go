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

func TestWithoutLiveMedium(t *testing.T) {
	disks := []Disk{{Path: "/dev/nvme0n1"}, {Path: "/dev/sdb", Transport: "usb"}}
	got := withoutLiveMedium(disks, "/dev/sdb")
	if len(got) != 1 || got[0].Path != "/dev/nvme0n1" {
		t.Errorf("el USB del instalador no debería aparecer: %+v", got)
	}
	if disks[1].Kind() != "USB" {
		t.Errorf("un disco por usb debería decir USB, dice %s", disks[1].Kind())
	}
}

func TestSkipZramAndVentoy(t *testing.T) {
	data := []byte(`{"blockdevices":[
	 {"name":"zram0","path":"/dev/zram0","size":66571993088,"type":"disk","rota":false},
	 {"name":"sdb","path":"/dev/sdb","size":61505273856,"type":"disk","tran":"usb","rota":true,"children":[
	  {"name":"sdb1","path":"/dev/sdb1","size":61471653376,"type":"part","fstype":"exfat","label":"Ventoy","partn":1},
	  {"name":"sdb2","path":"/dev/sdb2","size":33554432,"type":"part","fstype":"vfat","label":"VTOYEFI","partn":2}]},
	 {"name":"sda","path":"/dev/sda","size":1000204886016,"type":"disk","rota":true}]}`)
	disks, err := ParseLsblk(data)
	if err != nil {
		t.Fatal(err)
	}
	got := withoutLiveMedium(disks, "")
	if len(got) != 1 || got[0].Path != "/dev/sda" {
		t.Errorf("solo debería quedar /dev/sda (sin zram ni el USB de Ventoy): %+v", got)
	}
}
