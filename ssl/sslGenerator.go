package ssl

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"time"
	"unicode/utf8"
)

// CES default values that can be used to generate self-signed certs.
const (
	Country  = "DE"
	Province = "Lower Saxony"
	Locality = "Brunswick"
)

// maxOrganizationLength is the upper bound for the organization name and the organizational unit name
// (ub-organization-name and ub-organizational-unit-name, see RFC 5280).
const maxOrganizationLength = 64

type sslGenerator struct {
}

// NewSSLGenerator creates a new sslGenerator instance to generate a self-signed cert and key.
func NewSSLGenerator() *sslGenerator {
	return &sslGenerator{}
}

// GenerateSelfSignedCert generates a self-signed certificate for the ces and returns the certificate chain and the
// private key as string.
func (sg *sslGenerator) GenerateSelfSignedCert(fqdn string, domain string, certExpireDays int, country string,
	province string, locality string, altDNSNames []string) (string, string, error) {
	// create x509 certificate and key (ca)
	ca, caPrivateKey, err := sg.createCertTemplateWithKey(certExpireDays, domain, country, province, locality, altDNSNames)
	if err != nil {
		return "", "", fmt.Errorf("failed to create ca cert: %w", err)
	}
	sg.appendCaTemplate(ca)
	caCertBytes, err := x509.CreateCertificate(rand.Reader, ca, ca, &caPrivateKey.PublicKey, caPrivateKey)
	if err != nil {
		return "", "", err
	}

	// create x509 certificate and key
	cert, certPrivKey, err := sg.createCertTemplateWithKey(certExpireDays, domain, country, province, locality, altDNSNames)
	if err != nil {
		return "", "", fmt.Errorf("failed to create cert: %w", err)
	}
	sg.appendCertTemplate(cert, fqdn)

	certBytes, err := x509.CreateCertificate(rand.Reader, cert, ca, &certPrivKey.PublicKey, caPrivateKey)
	if err != nil {
		return "", "", err
	}

	formattedEncodeErrorMsg := "failed to encode certificate: %w"
	certPEM := new(bytes.Buffer)
	err = pem.Encode(certPEM, &pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certBytes,
	})
	if err != nil {
		return "", "", fmt.Errorf(formattedEncodeErrorMsg, err)
	}

	caCertPEM := new(bytes.Buffer)
	err = pem.Encode(caCertPEM, &pem.Block{
		Type:  "CERTIFICATE",
		Bytes: caCertBytes,
	})
	if err != nil {
		return "", "", fmt.Errorf(formattedEncodeErrorMsg, err)
	}

	certPrivKeyPEM := new(bytes.Buffer)
	err = pem.Encode(certPrivKeyPEM, &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(certPrivKey),
	})
	if err != nil {
		return "", "", fmt.Errorf(formattedEncodeErrorMsg, err)
	}

	chain := fmt.Sprintf("%s%s", certPEM.String(), caCertPEM.String())
	return chain, certPrivKeyPEM.String(), nil
}

func (sg *sslGenerator) createCertTemplateWithKey(validDays int, domain string, country string, province string, locality string, altDNSNames []string) (*x509.Certificate, *rsa.PrivateKey, error) {
	certPrivKey, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		return nil, nil, err
	}

	// generate a random serial number (a real cert authority would have some logic behind this)
	serialNumberLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serialNumber, err := rand.Int(rand.Reader, serialNumberLimit)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate serial number: %w", err)
	}

	certificate := &x509.Certificate{
		SerialNumber: serialNumber,
		Subject: pkix.Name{
			Country:            []string{country},
			Province:           []string{province},
			Locality:           []string{locality},
			Organization:       organizationValue(domain),
			OrganizationalUnit: organizationValue(domain),
		},
		DNSNames:    altDNSNames,
		NotBefore:   time.Now(),
		NotAfter:    time.Now().AddDate(0, 0, validDays),
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
	}
	return certificate, certPrivKey, nil
}

// organizationValue returns the value used for the O and OU attributes of the subject. The value is omitted if it
// exceeds the length limit of RFC 5280 because some clients reject such certificates.
func organizationValue(value string) []string {
	if utf8.RuneCountInString(value) > maxOrganizationLength {
		return nil
	}
	return []string{value}
}

func (sg *sslGenerator) appendCaTemplate(ca *x509.Certificate) {
	ca.Subject.CommonName = "CES Self Signed"
	ca.IsCA = true
	ca.KeyUsage = x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign
	ca.BasicConstraintsValid = true
}

func (sg *sslGenerator) appendCertTemplate(cert *x509.Certificate, fqdn string) {
	cert.KeyUsage = x509.KeyUsageDigitalSignature
	cert.SubjectKeyId = []byte{1, 2, 3, 4, 6}
	ip := net.ParseIP(fqdn)
	if ip != nil {
		cert.IPAddresses = append(cert.IPAddresses, ip)
	}
	cert.DNSNames = append(cert.DNSNames, fqdn)
	cert.DNSNames = append(cert.DNSNames, "local.cloudogu.com")
	// The CN is intentionally not set to the fqdn because the CN is limited to 64 characters (RFC 5280) while
	// a fqdn may be longer. Hostname verification uses the SANs (DNSNames/IPAddresses) instead.
}
