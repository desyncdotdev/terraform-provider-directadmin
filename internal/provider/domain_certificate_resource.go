package provider

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/desyncdotdev/terraform-provider-directadmin/internal/directadmin"
)

var (
	_ resource.Resource                = (*domainCertificateResource)(nil)
	_ resource.ResourceWithConfigure   = (*domainCertificateResource)(nil)
	_ resource.ResourceWithImportState = (*domainCertificateResource)(nil)
)

type domainCertificateResource struct {
	client *directadmin.Client
}

type domainCertificateModel struct {
	ID          types.String `tfsdk:"id"`
	Domain      types.String `tfsdk:"domain"`
	Certificate types.String `tfsdk:"certificate"`
	PrivateKey  types.String `tfsdk:"private_key"`
}

func newDomainCertificateResource() resource.Resource {
	return &domainCertificateResource{}
}

func (r *domainCertificateResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_domain_certificate"
}

func (r *domainCertificateResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The TLS certificate and private key of a domain. The certificate is installed even when " +
			"DirectAdmin does not trust it, such as a Cloudflare origin certificate, and the domain is taken off automatic " +
			"(Let's Encrypt) renewal. Destroying the resource deletes the certificate and puts the domain back on automatic renewal.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "The domain.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"domain": schema.StringAttribute{
				MarkdownDescription: "The domain, such as `example.com`, as it is in DirectAdmin.",
				Required:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.RequiresReplace()},
			},
			"certificate": schema.StringAttribute{
				MarkdownDescription: "The certificate, PEM-encoded.",
				Required:            true,
			},
			"private_key": schema.StringAttribute{
				MarkdownDescription: "The private key of the certificate, PEM-encoded.",
				Required:            true,
				Sensitive:           true,
			},
		},
	}
}

func (r *domainCertificateResource) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(*directadmin.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", "The provider did not hand over a DirectAdmin client.")
		return
	}
	r.client = client
}

func (r *domainCertificateResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan domainCertificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, plan); err != nil {
		resp.Diagnostics.AddError("Could not install the certificate", err.Error())
		return
	}
	plan.ID = plan.Domain
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *domainCertificateResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state domainCertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	files, err := r.client.GetCertificate(ctx, state.Domain.ValueString())
	if errors.Is(err, directadmin.ErrNotFound) {
		resp.State.RemoveResource(ctx)
		return
	}
	if err != nil {
		resp.Diagnostics.AddError("Could not read the certificate", err.Error())
		return
	}
	state.ID = state.Domain
	state.Certificate = samePEM(state.Certificate, files.Cert)
	state.PrivateKey = sameKey(state.PrivateKey, files.Key)
	resp.Diagnostics.Append(resp.State.Set(ctx, state)...)
}

func (r *domainCertificateResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan domainCertificateModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, plan); err != nil {
		resp.Diagnostics.AddError("Could not install the certificate", err.Error())
		return
	}
	plan.ID = plan.Domain
	resp.Diagnostics.Append(resp.State.Set(ctx, plan)...)
}

func (r *domainCertificateResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state domainCertificateModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.DeleteCertificate(ctx, state.Domain.ValueString()); err != nil {
		resp.Diagnostics.AddError("Could not delete the certificate", err.Error())
	}
}

// ImportState takes the domain as the import ID.
func (r *domainCertificateResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("domain"), req.ID)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), req.ID)...)
}

func (r *domainCertificateResource) put(ctx context.Context, m domainCertificateModel) error {
	return r.client.PutCertificate(ctx, m.Domain.ValueString(), directadmin.CertFiles{
		Cert: m.Certificate.ValueString(),
		Key:  m.PrivateKey.ValueString(),
	})
}

// samePEM keeps the value in the state when the server has the same PEM
// with other whitespace around it, so line endings are no change.
func samePEM(state types.String, server string) types.String {
	if !state.IsNull() && strings.TrimSpace(state.ValueString()) == strings.TrimSpace(server) {
		return state
	}
	return types.StringValue(server)
}

// sameKey keeps the key in the state when the server has the same key in
// another encoding, such as PKCS #8 for a PKCS #1 key.
func sameKey(state types.String, server string) types.String {
	if !state.IsNull() {
		a, errA := keyDER(state.ValueString())
		b, errB := keyDER(server)
		if errA == nil && errB == nil && bytes.Equal(a, b) {
			return state
		}
	}
	return samePEM(state, server)
}

// keyDER returns a PEM private key as PKCS #8 DER.
func keyDER(s string) ([]byte, error) {
	block, _ := pem.Decode([]byte(s))
	if block == nil {
		return nil, errors.New("no PEM block")
	}
	var key any
	var err error
	switch block.Type {
	case "RSA PRIVATE KEY":
		key, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY":
		key, err = x509.ParseECPrivateKey(block.Bytes)
	default:
		key, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	}
	if err != nil {
		return nil, err
	}
	return x509.MarshalPKCS8PrivateKey(key)
}
