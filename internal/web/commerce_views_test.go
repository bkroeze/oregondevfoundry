package web

import (
	"bytes"
	"html"
	"regexp"
	"testing"

	"github.com/bkroeze/oregon-dev-foundry/internal/commerce"
	"github.com/bkroeze/oregon-dev-foundry/internal/templates"
)

func TestProductViewHidesInactiveShippingFromPublic(t *testing.T) {
	product := commerce.Product{
		ID: 1,
		ShippingOptions: []commerce.ShippingOption{
			{ID: 1, Name: "Retired", AmountCents: 100, Active: false},
			{ID: 2, Name: "Current", AmountCents: 200, Active: true},
		},
	}
	public := productView(product, false)
	if len(public.ShippingOptions) != 1 || public.ShippingOptions[0].Name != "Current" {
		t.Fatalf("public shipping options = %#v", public.ShippingOptions)
	}
	admin := productView(product, true)
	if len(admin.ShippingOptions) != 2 {
		t.Fatalf("admin shipping options = %#v", admin.ShippingOptions)
	}
}

func TestAdminSKUOptionsRenderRawJSON(t *testing.T) {
	raw := "{\n  \"preview\": {\"width\": 1200},\n  \"label\": \"</textarea><script>alert(1)</script>&\"\n}"
	product := commerce.Product{
		ID:     1,
		SKUs:   []commerce.SKU{{ID: 2, OptionsJSON: raw}},
		Addons: []commerce.SKU{{ID: 3, OptionsJSON: "{}"}},
	}
	var rendered bytes.Buffer
	err := templates.AdminProductPage(templates.AdminProductData{
		Product: productView(product, true),
	}).Render(t.Context(), &rendered)
	if err != nil {
		t.Fatal(err)
	}
	fields := regexp.MustCompile(`(?s)<textarea name="options_json"[^>]*>(.*?)</textarea>`).FindAllStringSubmatch(rendered.String(), -1)
	if len(fields) != 3 {
		t.Fatalf("expected primary, add-on and new SKU option editors, got %d", len(fields))
	}
	for i, want := range []string{raw, "{}", ""} {
		if got := html.UnescapeString(fields[i][1]); got != want {
			t.Errorf("editor %d value = %q, want %q", i, got, want)
		}
	}
}
