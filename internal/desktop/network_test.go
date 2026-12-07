package desktop

import (
	"net"
	"reflect"
	"testing"
)

func TestLANURLsPrefersPrivateAndSkipsNonIPv4(t *testing.T) {
	ips := []net.IP{
		net.ParseIP("8.8.8.8"),
		net.ParseIP("192.168.1.20"),
		net.ParseIP("10.0.0.5"),
		net.ParseIP("127.0.0.1"),
		net.ParseIP("169.254.1.1"),
		net.ParseIP("::1"),
		net.ParseIP("192.168.1.20"),
	}
	got := LANURLs(8080, ips)
	want := []string{
		"http://10.0.0.5:8080/",
		"http://192.168.1.20:8080/",
		"http://8.8.8.8:8080/",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LANURLs = %v, want %v", got, want)
	}
}

func TestLANURLsEmpty(t *testing.T) {
	if got := LANURLs(8080, nil); len(got) != 0 {
		t.Fatalf("LANURLs = %v, want empty", got)
	}
}
