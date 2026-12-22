//go:build e2e

package e2e

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// startPublicFront stands where Caddy stands on the VPS: TLS with a certificate the client
// trusts through the system pool (SSL_CERT_FILE), proxying /v2 to provisiond without verifying
// provisiond's self-signed one, as server/Caddyfile does.
func startPublicFront() (func(), error) {
	cert, caPEM, err := issueCertificate()
	if err != nil {
		return func() {}, err
	}
	env.publicCA = filepath.Join(env.work, "public-ca.pem")
	if err := os.WriteFile(env.publicCA, caPEM, 0o644); err != nil {
		return func() {}, err
	}

	upstream, _ := url.Parse("https://" + provisiondAPI)
	var logins atomic.Uint32
	proxy := &httputil.ReverseProxy{
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(upstream)
			r.SetXForwarded()
			if r.In.URL.Path == "/v2/auth/login" {
				// Every person here has the same address, whose login limit the suite passes.
				n := logins.Add(1)
				r.Out.Header.Set("X-Forwarded-For", fmt.Sprintf("198.18.%d.%d", n>>8, n&0xff))
			}
		},
	}
	mux := http.NewServeMux()
	mux.Handle("/v2/", proxy)

	// One server per address: the pcs of pc_test.go reach it on the server's public one.
	var servers []*http.Server
	stop := func() {
		for _, srv := range servers {
			_ = srv.Close()
		}
	}
	for _, addr := range []string{publicAPI, roomsAPI} {
		listener, err := tls.Listen("tcp", addr, &tls.Config{Certificates: []tls.Certificate{cert}})
		if err != nil {
			return stop, fmt.Errorf("public front: %w", err)
		}
		srv := &http.Server{Handler: mux}
		servers = append(servers, srv)
		go func() { _ = srv.Serve(listener) }()
	}
	return stop, nil
}

// issueCertificate makes a CA and a certificate for the front's addresses signed by it.
func issueCertificate() (tls.Certificate, []byte, error) {
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	ca := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "shade e2e CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	ca, _ = x509.ParseCertificate(caDER)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	host, _, _ := net.SplitHostPort(publicAPI)
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: host},
		IPAddresses:  []net.IP{net.ParseIP(host), net.ParseIP(serverPublic)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &key.PublicKey, caKey)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	return tls.Certificate{Certificate: [][]byte{leafDER, caDER}, PrivateKey: key}, caPEM, nil
}

// fakeResend takes the emails provisiond sends through the Resend API, in its request shape.
type fakeResend struct {
	url  string
	srv  *http.Server
	mu   sync.Mutex
	sent []resendEmail
}

type resendEmail struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
	HTML    string   `json:"html"`
}

func startFakeResend() *fakeResend {
	r := &fakeResend{}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	r.url = "http://" + listener.Addr().String() + "/emails"
	r.srv = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		var m resendEmail
		if req.Method != http.MethodPost || req.URL.Path != "/emails" ||
			req.Header.Get("Authorization") != "Bearer re_e2e" || json.NewDecoder(req.Body).Decode(&m) != nil {
			http.Error(w, "unexpected request", http.StatusBadRequest)
			return
		}
		r.mu.Lock()
		r.sent = append(r.sent, m)
		r.mu.Unlock()
		_, _ = io.WriteString(w, `{"id":"e2e"}`)
	})}
	go func() { _ = r.srv.Serve(listener) }()
	return r
}

func (r *fakeResend) close() { _ = r.srv.Close() }

// waitEmail takes the first email sent to addr, so that the next login of the same person gets
// its own.
func (r *fakeResend) waitEmail(t *testing.T, addr string) resendEmail {
	t.Helper()
	var found resendEmail
	err := waitFor(func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		for i, m := range r.sent {
			if len(m.To) == 1 && m.To[0] == addr {
				found = m
				r.sent = slices.Delete(r.sent, i, i+1)
				return true
			}
		}
		return false
	})
	if err != nil {
		t.Fatalf("no email to %s", addr)
	}
	return found
}

// confirmLogin does what the page behind the email's button does when the person confirms.
func confirmLogin(t *testing.T, email resendEmail) {
	t.Helper()
	prefix := appURL + "/auth/"
	i := strings.Index(email.Text, prefix)
	if i < 0 {
		t.Fatalf("the email has no %s link:\n%s", prefix, email.Text)
	}
	token := strings.Fields(email.Text[i+len(prefix):])[0]

	if status, body := postPublic(t, "/v2/auth/confirm", map[string]any{"token": token}, nil); status != http.StatusOK {
		t.Fatalf("confirming the login: HTTP %d: %s", status, body)
	}
}

// postPublic calls a /v2 route as an app does, decoding a 200 into out.
func postPublic(t *testing.T, path string, body, out any) (status int, text string) {
	t.Helper()
	pool := x509.NewCertPool()
	caPEM, err := os.ReadFile(env.publicCA)
	if err != nil || !pool.AppendCertsFromPEM(caPEM) {
		t.Fatalf("reading the public CA: %v", err)
	}
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}}
	resp, err := client.Post("https://"+publicAPI+path, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode == http.StatusOK && out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatalf("%s: %v: %s", path, err, raw)
		}
	}
	return resp.StatusCode, string(raw)
}
