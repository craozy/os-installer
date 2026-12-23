package config

import (
	"strings"
	"testing"
)

func autoConfig() Config {
	return Config{
		Locale: "es_AR.UTF-8", Keymap: "latam", Timezone: "America/Argentina/Buenos_Aires",
		Mode: ModeAuto, Disk: "/dev/sda", RootFS: "btrfs",
		Bootloader: "limine", Kernel: "linux-cachyos", GPU: "auto", WM: "hyprland",
		Hostname: "cachy-pc", User: "juan", Password: "x", SameRootPassword: true,
	}
}

func TestValidateHappyPath(t *testing.T) {
	if err := autoConfig().Validate(); err != nil {
		t.Fatalf("esperaba nil, dio %v", err)
	}
}

func TestValidateManualNeedsRootAndBoot(t *testing.T) {
	c := autoConfig()
	c.Mode = ModeManual
	c.Parts = []Partition{{Path: "/dev/sda1", FS: "ext4", Mount: "/home", Format: true}}
	err := c.Validate()
	if err == nil || !strings.Contains(err.Error(), "/") {
		t.Fatalf("esperaba error por falta de /, dio %v", err)
	}
}
