// Command eutl writes the certificates of the EU trusted lists that Viewrab
// trusts for document signatures: the qualified certificate authorities for
// electronic signatures whose status is granted, in every national list the EU
// list of trusted lists points to. Expired ones stay, for signatures made
// while they were valid. The qualified timestamping units are left out: they
// would double the size, and a timestamp counts without them.
//
// It writes the certificates' DER, one after another, gzip-compressed, which
// Viewrab embeds, and beside it a text index of them for review.
//
// It fetches the lists over HTTPS only and does not check their XML signatures, so
// run it on a network you trust; the diff of its output is what a review sees.
//
//	go run ./tools/eutl -o internal/trust/eutl.der.gz
package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/xml"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// lotlURL is the EU list of trusted lists.
const lotlURL = "https://ec.europa.eu/tools/lotl/eu-lotl.xml"

// The URIs of ETSI TS 119 612 the selection rests on.
const (
	typeCAQC       = "http://uri.etsi.org/TrstSvc/Svctype/CA/QC"
	statusGranted  = "http://uri.etsi.org/TrstSvc/TrustedList/Svcstatus/granted"
	forSignatures  = "http://uri.etsi.org/TrstSvc/TrustedList/SvcInfoExt/ForeSignatures"
	forSeals       = "http://uri.etsi.org/TrstSvc/TrustedList/SvcInfoExt/ForeSeals"
	forWebAuth     = "http://uri.etsi.org/TrstSvc/TrustedList/SvcInfoExt/ForWebSiteAuthentication"
	mimeTrustedXML = "application/vnd.etsi.tsl+xml"
)

// list is the part of a trusted list the command reads. encoding/xml matches
// the local names, whatever the namespace prefixes.
type list struct {
	Territory string    `xml:"SchemeInformation>SchemeTerritory"`
	Pointers  []pointer `xml:"SchemeInformation>PointersToOtherTSL>OtherTSLPointer"`
	Providers []struct {
		Name     []string  `xml:"TSPInformation>TSPName>Name"`
		Services []service `xml:"TSPServices>TSPService"`
	} `xml:"TrustServiceProviderList>TrustServiceProvider"`
}

type pointer struct {
	Location  string   `xml:"TSLLocation"`
	MimeTypes []string `xml:"AdditionalInformation>OtherInformation>MimeType"`
	Territory []string `xml:"AdditionalInformation>OtherInformation>SchemeTerritory"`
}

type service struct {
	Type   string   `xml:"ServiceInformation>ServiceTypeIdentifier"`
	Name   []string `xml:"ServiceInformation>ServiceName>Name"`
	Status string   `xml:"ServiceInformation>ServiceStatus"`
	Certs  []string `xml:"ServiceInformation>ServiceDigitalIdentity>DigitalId>X509Certificate"`
	Uses   []string `xml:"ServiceInformation>ServiceInformationExtensions>Extension>AdditionalServiceInformation>URI"`
}

// entry is a certificate chosen, with where it comes from.
type entry struct {
	cert                 *x509.Certificate
	territory, tsp, kind string
}

var client = &http.Client{Timeout: 90 * time.Second}

// fetch reads the trusted list at url, over HTTPS: a list published over
// HTTP is asked for over HTTPS instead. A failed request is tried three times.
func fetch(url string) (*list, error) {
	url = strings.Replace(url, "http://", "https://", 1)
	var err error
	for attempt := range 3 {
		if attempt > 0 {
			time.Sleep(2 * time.Second)
		}
		var l *list
		if l, err = get(url); err == nil {
			return l, nil
		}
	}
	return nil, err
}

func get(url string) (*list, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "viewrab-eutl/1")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, err
	}
	var l list
	if err := xml.Unmarshal(body, &l); err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	return &l, nil
}

// wanted reports whether s is a granted qualified CA for electronic
// signatures, and names its kind.
func wanted(s service) (string, bool) {
	if s.Status != statusGranted {
		return "", false
	}
	switch s.Type {
	case typeCAQC:
		// A CA for seals or web sites only says so; one that says nothing
		// issues certificates for every purpose.
		if slices.Contains(s.Uses, forSignatures) {
			return "CA/QC", true
		}
		if slices.Contains(s.Uses, forSeals) || slices.Contains(s.Uses, forWebAuth) {
			return "", false
		}
		return "CA/QC", true
	}
	return "", false
}

func first(names []string) string {
	if len(names) == 0 {
		return "?"
	}
	return strings.TrimSpace(names[0])
}

func main() {
	out := flag.String("o", "internal/trust/eutl.der.gz", "the file to write; its index goes beside it, as .txt")
	flag.Parse()
	lotl, err := fetch(lotlURL)
	if err != nil {
		log.Fatal(err)
	}
	seen := map[[32]byte]bool{}
	var entries []entry
	var failed []string
	for _, p := range lotl.Pointers {
		if !slices.Contains(p.MimeTypes, mimeTrustedXML) || p.Location == lotlURL {
			continue
		}
		territory := strings.Join(p.Territory, "")
		if territory == "UK" {
			continue // no longer an EU trusted list
		}
		l, err := fetch(p.Location)
		if err != nil {
			log.Printf("skipping %s: %v", territory, err)
			failed = append(failed, territory)
			continue
		}
		n := 0
		for _, tsp := range l.Providers {
			for _, s := range tsp.Services {
				kind, ok := wanted(s)
				if !ok {
					continue
				}
				for _, b64 := range s.Certs {
					der, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(b64), ""))
					if err != nil {
						continue
					}
					c, err := x509.ParseCertificate(der)
					if err != nil {
						continue
					}
					sum := sha256.Sum256(der)
					if seen[sum] {
						continue
					}
					seen[sum] = true
					entries = append(entries, entry{c, l.Territory, first(tsp.Name), kind})
					n++
				}
			}
		}
		log.Printf("%s: %d certificates", l.Territory, n)
	}
	if len(failed) > 0 {
		log.Fatalf("lists that could not be read: %v; nothing written", failed)
	}
	slices.SortFunc(entries, func(a, b entry) int {
		return strings.Compare(a.territory+a.tsp+a.cert.Subject.String(), b.territory+b.tsp+b.cert.Subject.String())
	})
	var der, index bytes.Buffer
	fmt.Fprintf(&index, "# The qualified CAs for electronic signatures, status granted, of the EU\n")
	fmt.Fprintf(&index, "# trusted lists: %d certificates, in %s.\n", len(entries), filepath.Base(*out))
	fmt.Fprintf(&index, "# Generated %s from %s by tools/eutl.\n", time.Now().UTC().Format("2006-01-02"), lotlURL)
	fmt.Fprintf(&index, "# territory · provider · subject · valid until · SHA-256\n")
	for _, e := range entries {
		der.Write(e.cert.Raw)
		fmt.Fprintf(&index, "%s · %s · %s · %s · %x\n", e.territory, e.tsp, e.cert.Subject.CommonName,
			e.cert.NotAfter.UTC().Format("2006-01-02"), sha256.Sum256(e.cert.Raw))
	}
	var gz bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&gz, gzip.BestCompression)
	zw.Write(der.Bytes())
	if err := zw.Close(); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, gz.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(strings.TrimSuffix(*out, ".der.gz")+".txt", index.Bytes(), 0o644); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %d certificates, %d bytes, to %s", len(entries), gz.Len(), *out)
}
