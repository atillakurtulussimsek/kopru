//go:build darwin || linux

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const (
	tunAddr   = "198.18.0.1"
	stateFile = "/var/run/kopru.json"
)

// 0/1 + 128/1, mevcut varsayılan rotayı silmeden tüm IPv4 trafiğini tünele alır.
var splitRoutes = []string{"0.0.0.0/1", "128.0.0.0/1"}

type netState struct {
	Iface string   `json:"iface"`
	Port  int      `json:"port"`
	ADB   string   `json:"adb"`
	DNS   []string `json:"dns"`
}

// netLink, Köprü dışındaki bir bağlantı ve varsayılan ağ geçidi.
type netLink struct {
	Iface  string
	Router string
}

func sh(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return nil
}

func saveState(st *netState) error {
	b, _ := json.Marshal(st)
	return os.WriteFile(stateFile, b, 0o644)
}
