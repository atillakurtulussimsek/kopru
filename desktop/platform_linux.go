//go:build linux

package main

import (
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
)

const (
	tunName        = "kopru0"
	adbInstallHint = "sudo apt install adb"
)

func userHome(u string) string {
	if pw, err := user.Lookup(u); err == nil {
		return pw.HomeDir
	}
	return filepath.Join("/home", u)
}

func adbCandidates(home string) []string {
	return []string{
		"/usr/bin/adb",
		"/usr/local/bin/adb",
		"/usr/lib/android-sdk/platform-tools/adb",
		filepath.Join(home, "Android/Sdk/platform-tools/adb"),
		"/snap/bin/adb",
	}
}

// invokingUser, adb'nin hangi kullanıcı adına çalışacağını bulur: sudo ile
// çağıranı, servis modunda ise ekranda (seat0) aktif oturumu olan kullanıcıyı.
// Root olarak çalışan adb farklı bir anahtar kullanır ve telefon yeniden izin ister.
func invokingUser() string {
	if u := os.Getenv("SUDO_USER"); u != "" && u != "root" {
		return u
	}
	if out, err := exec.Command("loginctl", "show-seat", "seat0", "-p", "ActiveSession", "--value").Output(); err == nil {
		if sid := strings.TrimSpace(string(out)); sid != "" {
			if out, err := exec.Command("loginctl", "show-session", sid, "-p", "Name", "--value").Output(); err == nil {
				if u := strings.TrimSpace(string(out)); u != "" && u != "root" && u != "gdm" {
					return u
				}
			}
		}
	}
	return ""
}
