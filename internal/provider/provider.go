// Package provider is the OpenTofu and Terraform provider for DirectAdmin.
package provider

import (
	"context"
	"os"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/desyncdotdev/terraform-provider-directadmin/internal/directadmin"
)

var _ provider.Provider = (*directadminProvider)(nil)

type directadminProvider struct {
	version string
}

type providerModel struct {
	URL      types.String `tfsdk:"url"`
	Username types.String `tfsdk:"username"`
	LoginKey types.String `tfsdk:"login_key"`
}

// New returns a function that creates the provider, as providerserver needs.
func New(version string) func() provider.Provider {
	return func() provider.Provider {
		return &directadminProvider{version: version}
	}
}

func (p *directadminProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "directadmin"
	resp.Version = p.version
}

func (p *directadminProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Install TLS certificates on a [DirectAdmin](https://www.directadmin.com) server.",
		Attributes: map[string]schema.Attribute{
			"url": schema.StringAttribute{
				MarkdownDescription: "Address of the DirectAdmin server, such as `https://da.example.com:2222`. Can also be set with `DIRECTADMIN_URL`.",
				Optional:            true,
			},
			"username": schema.StringAttribute{
				MarkdownDescription: "DirectAdmin user that owns the domains. Can also be set with `DIRECTADMIN_USERNAME`.",
				Optional:            true,
			},
			"login_key": schema.StringAttribute{
				MarkdownDescription: "Login key of that user. Can also be set with `DIRECTADMIN_LOGIN_KEY`.",
				Optional:            true,
				Sensitive:           true,
			},
		},
	}
}

func (p *directadminProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...)
	if resp.Diagnostics.HasError() {
		return
	}

	value := func(v types.String, env string) string {
		if !v.IsNull() && !v.IsUnknown() {
			return v.ValueString()
		}
		return os.Getenv(env)
	}
	url := value(cfg.URL, "DIRECTADMIN_URL")
	username := value(cfg.Username, "DIRECTADMIN_USERNAME")
	loginKey := value(cfg.LoginKey, "DIRECTADMIN_LOGIN_KEY")

	for _, missing := range []struct{ attr, env, value string }{
		{"url", "DIRECTADMIN_URL", url},
		{"username", "DIRECTADMIN_USERNAME", username},
		{"login_key", "DIRECTADMIN_LOGIN_KEY", loginKey},
	} {
		if missing.value == "" {
			resp.Diagnostics.AddAttributeError(path.Root(missing.attr), "No "+missing.attr,
				"Set "+missing.attr+" in the provider block or the "+missing.env+" environment variable.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}

	client, err := directadmin.New(directadmin.Config{
		URL:       url,
		Username:  username,
		LoginKey:  loginKey,
		UserAgent: "terraform-provider-directadmin/" + p.version + " (+https://github.com/desyncdotdev/terraform-provider-directadmin)",
	})
	if err != nil {
		resp.Diagnostics.AddAttributeError(path.Root("url"), "Could not set up the DirectAdmin client", err.Error())
		return
	}
	resp.ResourceData = client
}

func (p *directadminProvider) Resources(context.Context) []func() resource.Resource {
	return []func() resource.Resource{newDomainCertificateResource}
}

func (p *directadminProvider) DataSources(context.Context) []func() datasource.DataSource {
	return nil
}
