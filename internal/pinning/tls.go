package pinning

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"fmt"
)

// TLSConfig returns a tls.Config that accepts only the pinned leaf certificate.
// Подходит для учебного стенда с самоподписанным сертификатом.
func TLSConfig(pinned *x509.Certificate) *tls.Config {
	pinDER := pinned.Raw
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		// Цепочку и CA проверяем вручную, сравнивая лист с зашитым cert A.
		InsecureSkipVerify: true,
		VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return fmt.Errorf("pinning: сервер не прислал сертификат")
			}
			leaf, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return fmt.Errorf("pinning: разбор сертификата: %w", err)
			}
			if !bytes.Equal(leaf.Raw, pinDER) {
				return fmt.Errorf(
					"SSL pinning: сертификат сервера не совпадает с зашитым (ожидался cert A; возможно на сервере включён другой ключ, например cert B)",
				)
			}
			return nil
		},
	}
}
