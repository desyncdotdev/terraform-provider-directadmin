package provider

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func pemOf(typ string, der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}))
}

// DirectAdmin may hand back a key in another encoding than it was sent in.
func TestSameKey(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8 := func(k any) string {
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return pemOf("PRIVATE KEY", der)
	}
	ecDER, err := x509.MarshalECPrivateKey(ecKey)
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name, state, server string
		keep                bool
	}{
		{"PKCS #1 and PKCS #8", pemOf("RSA PRIVATE KEY", x509.MarshalPKCS1PrivateKey(rsaKey)), pkcs8(rsaKey), true},
		{"SEC 1 and PKCS #8", pemOf("EC PRIVATE KEY", ecDER), pkcs8(ecKey), true},
		{"other whitespace", pkcs8(rsaKey), pkcs8(rsaKey) + "\n", true},
		{"another key", pkcs8(rsaKey), pkcs8(other), false},
		{"not a key", "KEY", "OTHER", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := sameKey(types.StringValue(tc.state), tc.server)
			if keep := got.ValueString() == tc.state; keep != tc.keep {
				t.Errorf("kept the state: %v, want %v", keep, tc.keep)
			}
		})
	}
}
