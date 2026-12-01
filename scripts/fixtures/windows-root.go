//go:build windows

// Install a disposable fixture root in the Windows test user's certificate store.
package main

import (
	"crypto/x509"
	"encoding/pem"
	"errors"
	"log"
	"os"
	"syscall"
	"unsafe"
)

func install(path string) error {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	block, _ := pem.Decode(encoded)
	if block == nil || block.Type != "CERTIFICATE" {
		return errors.New("expected a fixture CA certificate")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil || !cert.IsCA || cert.Subject.CommonName != "Familiar visitor fixture" {
		return errors.New("unexpected visitor test certificate")
	}
	context, err := syscall.CertCreateCertificateContext(syscall.X509_ASN_ENCODING, &cert.Raw[0], uint32(len(cert.Raw)))
	if err != nil {
		return err
	}
	defer syscall.CertFreeCertificateContext(context)
	root, _ := syscall.UTF16PtrFromString("ROOT")
	open := syscall.NewLazyDLL("crypt32.dll").NewProc("CertOpenSystemStoreW")
	store, _, err := open.Call(0, uintptr(unsafe.Pointer(root)))
	if store == 0 {
		return err
	}
	defer syscall.CertCloseStore(syscall.Handle(store), 0)
	return syscall.CertAddCertificateContextToStore(syscall.Handle(store), context, syscall.CERT_STORE_ADD_ALWAYS, nil)
}

func main() {
	if len(os.Args) != 2 {
		log.Fatal("usage: windows-root FIXTURE_CA.pem")
	}
	if err := install(os.Args[1]); err != nil {
		log.Fatal(err)
	}
}
