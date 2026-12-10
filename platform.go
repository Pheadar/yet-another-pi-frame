package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// onPi: the full appliance (systemd units, kiosk, Wi-Fi, HDMI control) lives in /usr/local/share/frame.
// Anywhere else the frame is a plain server: data in the user's config folder, screen in a browser.
func onPi() bool {
	_, err := os.Stat("/usr/local/share/frame")
	return runtime.GOOS == "linux" && err == nil
}

func defaultData() string {
	if onPi() || inDocker() {
		return "/data"
	}
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "yet-another-pi-frame")
	}
	return "frame-data"
}

func defaultAddr() string {
	if onPi() {
		return ":80"
	}
	return ":8080"
}

func inDocker() bool {
	_, err := os.Stat("/.dockerenv")
	return err == nil
}

// openBrowser shows the screen page on a desktop, the way cog does on the Pi.
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

// tlsConfig loads or makes a self-signed certificate in the data folder.
// TLS 1.3 only; Go negotiates the hybrid post-quantum key exchange X25519MLKEM768 by default.
func tlsConfig(data string) (*tls.Config, error) {
	crt, key := filepath.Join(data, "tls.crt"), filepath.Join(data, "tls.key")
	if _, err := os.Stat(crt); err != nil {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return nil, err
		}
		host, _ := os.Hostname()
		sn, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
		t := &x509.Certificate{SerialNumber: sn, Subject: pkix.Name{CommonName: "Yet Another Pi Frame"},
			DNSNames: []string{host, host + ".local", "localhost"}, NotBefore: time.Now().Add(-time.Hour),
			NotAfter: time.Now().AddDate(10, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature,
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		der, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
		if err != nil {
			return nil, err
		}
		kb, _ := x509.MarshalECPrivateKey(k)
		if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0600); err != nil {
			return nil, err
		}
		if err := os.WriteFile(crt, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0644); err != nil {
			return nil, err
		}
	}
	c, err := tls.LoadX509KeyPair(crt, key)
	if err != nil {
		return nil, err
	}
	return &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{c},
		CurvePreferences: []tls.CurveID{tls.X25519MLKEM768, tls.X25519}}, nil
}
