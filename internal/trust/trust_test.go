package trust

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"strings"
	"testing"
)

//go:embed eutl.txt
var index string

func TestEUHoldsEveryIndexedAuthority(t *testing.T) {
	p, err := EU()
	if err != nil {
		t.Fatal(err)
	}
	n := len(p.Subjects()) // deprecated for system pools only
	lines := 0
	sc := bufio.NewScanner(strings.NewReader(index))
	for sc.Scan() {
		if !strings.HasPrefix(sc.Text(), "#") {
			lines++
		}
	}
	if n == 0 || n != lines {
		t.Errorf("the pool holds %d certificates, the index lists %d", n, lines)
	}
	if !strings.Contains(index, "A-Trust GmbH · a-sign-premium-mobile-09") {
		t.Error("the index lacks A-Trust's qualified signing CA")
	}
	if q, _ := EU(); q != p {
		t.Error("EU read the certificates again")
	}
}

func TestPoolRejectsDamage(t *testing.T) {
	if _, err := pool([]byte("not gzip")); err == nil {
		t.Error("pool accepted bytes that are not gzip")
	}
	if _, err := pool(eutl[:len(eutl)/2]); err == nil {
		t.Error("pool accepted a truncated file")
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	zw.Write([]byte{0x30, 0x03, 0x02, 0x01, 0x01})
	zw.Close()
	if _, err := pool(buf.Bytes()); err == nil {
		t.Error("pool accepted a value that is no certificate")
	}
}
