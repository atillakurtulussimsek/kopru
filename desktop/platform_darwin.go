//go:build darwin

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	tunName        = "utun"
	adbInstallHint = "brew install android-platform-tools"
)

func adbCandidates(home string) []string {
	return []string{
		"/opt/homebrew/bin/adb",
		"/usr/local/bin/adb",
		filepath.Join(home, "Library/Android/sdk/platform-tools/adb"),
	}
}

// invokingUser, adb'nin hangi kullanıcı adına çalışacağını bulur: sudo ile
// çağıranı, servis modunda ise ekranda oturum açmış kullanıcıyı.
func invokingUser() string {
	if u := os.Getenv("SUDO_USER"); u != "" && u != "root" {
		return u
	}
	out, err := exec.Command("stat", "-f", "%Su", "/dev/console").Output()
	if err != nil {
		return ""
	}
	u := strings.TrimSpace(string(out))
	if u == "" || u == "root" || u == "loginwindow" || u == "_mbsetupuser" {
		return ""
	}
	return u
}

func userHome(u string) string { return filepath.Join("/Users", u) }
