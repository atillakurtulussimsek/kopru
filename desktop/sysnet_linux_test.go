//go:build linux

package main

import (
	"reflect"
	"testing"
)

func TestParseDefaultRoutes(t *testing.T) {
	out := `default via 192.168.43.1 dev wlp2s0 proto dhcp src 192.168.43.20 metric 600
default via 10.0.0.1 dev enp3s0 proto dhcp metric 100 linkdown
default dev kopru0 scope link
`
	got := parseDefaultRoutes(out)
	want := []netLink{{Iface: "wlp2s0", Router: "192.168.43.1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
