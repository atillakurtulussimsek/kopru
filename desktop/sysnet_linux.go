//go:build linux

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
)

// setupNetwork: arayüze adres ver, 0/1 ve 128/1 rotalarını tünele yönlendir,
// DNS'i systemd-resolved üzerinden tünele bağla ("~." = tüm alan adları).
func setupNetwork(st *netState) error {
	// NetworkManager'ın arayüze karışmasını engelle (yoksa hata vermez).
	exec.Command("nmcli", "device", "set", st.Iface, "managed", "no").Run()
	sh("ip", "addr", "flush", "dev", st.Iface)
	if err := sh("ip", "addr", "add", tunAddr+"/32", "dev", st.Iface); err != nil {
		return err
	}
	if err := sh("ip", "link", "set", "dev", st.Iface, "up"); err != nil {
		return err
	}
	for _, r := range splitRoutes {
		if err := sh("ip", "route", "replace", r, "dev", st.Iface); err != nil {
			return err
		}
	}
	if err := setDNS(st.Iface, st.DNS); err != nil {
		return err
	}
	return saveState(st)
}

func setDNS(iface string, servers []string) error {
	if _, err := exec.LookPath("resolvectl"); err != nil {
		return nil // resolved yoksa sistem DNS'i olduğu gibi kalır (trafik yine tünelden geçer)
	}
	if err := sh("resolvectl", append([]string{"dns", iface}, servers...)...); err != nil {
		return err
	}
	if err := sh("resolvectl", "domain", iface, "~."); err != nil {
		return err
	}
	sh("resolvectl", "default-route", iface, "yes")
	sh("resolvectl", "flush-caches")
	return nil
}

func teardownNetwork(st *netState) {
	iface := st.Iface
	if iface == "" {
		iface = tunName
	}
	for _, r := range splitRoutes {
		sh("ip", "route", "del", r, "dev", iface)
	}
	if _, err := exec.LookPath("resolvectl"); err == nil {
		sh("resolvectl", "revert", iface)
		sh("resolvectl", "flush-caches")
	}
	os.Remove(stateFile)
}

// cleanupStale, çökme sonrası kalan rota/DNS/adb ayarlarını temizler.
func cleanupStale() bool {
	b, err := os.ReadFile(stateFile)
	if err != nil {
		return false
	}
	var st netState
	if json.Unmarshal(b, &st) != nil {
		os.Remove(stateFile)
		return false
	}
	teardownNetwork(&st)
	if st.ADB != "" {
		(&ADB{Path: st.ADB}).RemoveForward(st.Port)
	}
	return true
}

// otherNetworks, Köprü dışında varsayılan rotası olan bağlantıları (Wi-Fi,
// Ethernet…) döndürür.
func otherNetworks() []netLink {
	out, err := exec.Command("ip", "-4", "route", "show", "default").Output()
	if err != nil {
		return nil
	}
	return parseDefaultRoutes(string(out))
}

func parseDefaultRoutes(out string) []netLink {
	var links []netLink
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "linkdown") {
			continue
		}
		var l netLink
		f := strings.Fields(line)
		for i := 0; i+1 < len(f); i++ {
			switch f[i] {
			case "dev":
				l.Iface = f[i+1]
			case "via":
				l.Router = f[i+1]
			}
		}
		if l.Iface != "" && l.Iface != tunName {
			links = append(links, l)
		}
	}
	return links
}
