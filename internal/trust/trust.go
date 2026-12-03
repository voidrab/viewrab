// Package trust holds the certificate authorities Viewrab trusts for document
// signatures besides the system's: the qualified authorities for electronic
// signatures of the EU trusted lists, which the system's store of web-site
// authorities leaves out. tools/eutl writes them; eutl.txt lists them.
package trust

import (
	"bytes"
	"compress/gzip"
	"crypto/x509"
	_ "embed"
	"fmt"
	"io"
	"sync"
)

// Name names the authorities of EU in a sentence, as in "a trusted authority
// of the EU trusted lists".
const Name = "the EU trusted lists"

//go:embed eutl.der.gz
var eutl []byte

// EU returns a pool of the EU trusted lists' qualified authorities for
// electronic signatures. It reads them once, on the first call.
var EU = sync.OnceValues(func() (*x509.CertPool, error) { return pool(eutl) })

// pool returns the certificates of gz, DER one after another, gzip-compressed.
func pool(gz []byte) (*x509.CertPool, error) {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, fmt.Errorf("trust: %w", err)
	}
	der, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("trust: %w", err)
	}
	certs, err := x509.ParseCertificates(der)
	if err != nil {
		return nil, fmt.Errorf("trust: %w", err)
	}
	p := x509.NewCertPool()
	for _, c := range certs {
		p.AddCert(c)
	}
	return p, nil
}
