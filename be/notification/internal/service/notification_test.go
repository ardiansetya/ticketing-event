package service

import (
	"strings"
	"testing"
)

func TestRupiah(t *testing.T) {
	for in, want := range map[int64]string{0: "0", 75000: "75.000", 300000: "300.000", 1500000: "1.500.000"} {
		if got := rupiah(in); got != want {
			t.Errorf("rupiah(%d) = %s, want %s", in, got, want)
		}
	}
}

func TestBuildTicketMail(t *testing.T) {
	msg := string(buildTicketMail("a@x.test", "b@x.test", "E-tiket: Jazz", "<p>hi</p>", make([]byte, 100)))
	for _, want := range []string{"To: b@x.test\r\n", "multipart/related", "Content-ID: <qr>", "<p>hi</p>"} {
		if !strings.Contains(msg, want) {
			t.Errorf("mail missing %q", want)
		}
	}
	for _, line := range strings.Split(msg, "\r\n") {
		if len(line) > 998 { // RFC 5322 hard limit
			t.Fatalf("line too long: %d", len(line))
		}
	}
}
