package app

import (
	"net"
	"net/http/httptest"

	"testing"
)

func TestLocalNetwork(t *testing.T) {
	for _, input := range []string{"0.0.0.0", "127.0.0.1", "8.8.8.8", "::1", "invalid"} {
		if _, err := selectLAN(input); err == nil {
			t.Fatal(input)
		}
	}
	for _, name := range []string{"VMware Network Adapter VMnet8", "vEthernet (Default Switch)", "docker0", "tun0"} {
		if !virtualLAN(net.Interface{Name: name}) {
			t.Fatal(name)
		}
	}
	const host = "bolema.example"
	h := new(service).lanHandler("")
	for addr, status := range map[string]int{"192.168.1.80:5000": 200, "192.168.2.10:5000": 200, "203.0.113.10:5000": 200} {
		req := httptest.NewRequest("GET", "http://"+host+"/", nil)
		req.RemoteAddr = addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatal(addr, w.Code)
		}
	}
}
