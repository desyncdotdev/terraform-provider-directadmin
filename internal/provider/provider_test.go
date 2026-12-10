package provider

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	tfresource "github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

const (
	testUser = "user"
	testKey  = "login-key"
)

var factories = map[string]func() (tfprotov6.ProviderServer, error){
	"directadmin": providerserver.NewProtocol6WithError(New("test")()),
}

// fakeServer is a DirectAdmin server with the domain-tls calls the provider
// uses. Like DirectAdmin, it hands back the PEM files with a newline added.
type fakeServer struct {
	mu    sync.Mutex
	certs map[string]struct{ cert, key string } // domain -> files
	query map[string]string                     // last query of each method
}

func newFakeServer(t *testing.T, domains ...string) (*fakeServer, string) {
	f := &fakeServer{certs: map[string]struct{ cert, key string }{}, query: map[string]string{}}
	known := map[string]bool{}
	for _, d := range domains {
		known[d] = true
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); !ok || u != testUser || p != testKey {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"type":"UNAUTHORIZED"}`))
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/api/domain-tls/domains/"), "/")
		if len(parts) < 3 || parts[1] != "certs" || parts[0] != parts[2] || !known[parts[0]] {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"type":"NOT_FOUND"}`))
			return
		}
		domain := parts[0]
		files := len(parts) == 4 && parts[3] == "files"

		f.mu.Lock()
		defer f.mu.Unlock()
		f.query[r.Method] = r.URL.RawQuery
		switch {
		case r.Method == http.MethodGet && files:
			c, ok := f.certs[domain]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				_, _ = w.Write([]byte(`{"type":"NOT_FOUND"}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"cert": c.cert + "\n", "key": c.key + "\n", "chain": []string{}})
		case r.Method == http.MethodPut && files:
			var in struct {
				Cert  string   `json:"cert"`
				Key   string   `json:"key"`
				Chain []string `json:"chain"`
			}
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Cert == "" || in.Key == "" || in.Chain == nil {
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"type":"BAD_REQUEST","message":"cert, key and chain are required"}`))
				return
			}
			f.certs[domain] = struct{ cert, key string }{in.Cert, in.Key}
			_ = json.NewEncoder(w).Encode(map[string]any{"cert": in.Cert, "key": in.Key, "chain": in.Chain})
		case r.Method == http.MethodDelete && !files:
			delete(f.certs, domain)
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	t.Cleanup(srv.Close)
	return f, srv.URL
}

func config(url, domain, cert, key string) string {
	return fmt.Sprintf(`
provider "directadmin" {
  url       = %q
  username  = %q
  login_key = %q
}

resource "directadmin_domain_certificate" "this" {
  domain      = %q
  certificate = %q
  private_key = %q
}
`, url, testUser, testKey, domain, cert, key)
}

func TestDomainCertificate(t *testing.T) {
	f, url := newFakeServer(t, "example.com")
	installed := func(cert, key string) tfresource.TestCheckFunc {
		return func(*terraform.State) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			c := f.certs["example.com"]
			if c.cert != cert || c.key != key {
				return fmt.Errorf("server has %q/%q, want %q/%q", c.cert, c.key, cert, key)
			}
			if f.query[http.MethodPut] != "force=true&update-acme-skiplist=true" {
				return fmt.Errorf("PUT query is %q", f.query[http.MethodPut])
			}
			return nil
		}
	}

	tfresource.UnitTest(t, tfresource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy: func(*terraform.State) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if _, ok := f.certs["example.com"]; ok {
				return fmt.Errorf("certificate still installed")
			}
			if f.query[http.MethodDelete] != "update-acme-skiplist=true" {
				return fmt.Errorf("DELETE query is %q", f.query[http.MethodDelete])
			}
			return nil
		},
		Steps: []tfresource.TestStep{
			{
				// The newline the server adds is no change: the step fails on a non-empty plan after apply.
				Config: config(url, "example.com", "CERT-1", "KEY-1"),
				Check: tfresource.ComposeTestCheckFunc(
					installed("CERT-1", "KEY-1"),
					tfresource.TestCheckResourceAttr("directadmin_domain_certificate.this", "id", "example.com"),
					tfresource.TestCheckResourceAttr("directadmin_domain_certificate.this", "certificate", "CERT-1"),
				),
			},
			{
				Config: config(url, "example.com", "CERT-2", "KEY-2"),
				Check:  installed("CERT-2", "KEY-2"),
			},
			{
				ResourceName:            "directadmin_domain_certificate.this",
				ImportState:             true,
				ImportStateId:           "example.com",
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"certificate", "private_key"},
			},
		},
	})
}

// A certificate changed or deleted in DirectAdmin shows up in the plan.
func TestDomainCertificateDrift(t *testing.T) {
	f, url := newFakeServer(t, "example.com")
	change := func(set func()) func() {
		return func() {
			f.mu.Lock()
			defer f.mu.Unlock()
			set()
		}
	}

	tfresource.UnitTest(t, tfresource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []tfresource.TestStep{
			{Config: config(url, "example.com", "CERT", "KEY")},
			{
				PreConfig: change(func() { f.certs["example.com"] = struct{ cert, key string }{"OTHER", "KEY"} }),
				Config:    config(url, "example.com", "CERT", "KEY"),
				Check: func(*terraform.State) error {
					if f.certs["example.com"].cert != "CERT" {
						return fmt.Errorf("changed certificate was not put back")
					}
					return nil
				},
			},
			{
				PreConfig: change(func() { delete(f.certs, "example.com") }),
				Config:    config(url, "example.com", "CERT", "KEY"),
				Check: func(*terraform.State) error {
					if _, ok := f.certs["example.com"]; !ok {
						return fmt.Errorf("deleted certificate was not installed again")
					}
					return nil
				},
			},
		},
	})
}

func TestDomainCertificateErrors(t *testing.T) {
	_, url := newFakeServer(t, "example.com")
	tfresource.UnitTest(t, tfresource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []tfresource.TestStep{
			{
				Config:      config(url, "unknown.example", "CERT", "KEY"),
				ExpectError: regexp.MustCompile(`Could not install the certificate`),
			},
			{
				Config: strings.Replace(config(url, "example.com", "CERT", "KEY"), testKey, "wrong", 1),
				ExpectError: regexp.MustCompile(
					`401 UNAUTHORIZED \(check the username and login key`),
			},
		},
	})
}
