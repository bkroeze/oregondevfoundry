package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/bkroeze/oregon-dev-foundry/internal/commerce"
	"github.com/bkroeze/oregon-dev-foundry/internal/templates"
)

func (h Handler) signageInquiryURL(ctx context.Context, product commerce.Product) (string, error) {
	if !h.config.ServicesEnabled {
		return "/#contact", nil
	}
	preview, err := h.signageProduct(ctx)
	if errors.Is(err, commerce.ErrNotFound) {
		return "/#contact", nil
	}
	if err != nil {
		return "", err
	}
	if preview.Active && preview.ID == product.ID {
		return "/shop/vending-signage", nil
	}
	return "/#contact", nil
}

func isInquiryOnlySignage(product commerce.Product) bool {
	return strings.EqualFold(product.Slug, "vending-signage") || strings.EqualFold(product.MasterSKU, "SLATE-SIGNAGE")
}

func (h Handler) signageProduct(ctx context.Context) (commerce.Product, error) {
	product, err := h.commerce.ProductBySlug(ctx, "vending-signage")
	if errors.Is(err, commerce.ErrNotFound) {
		return h.commerce.ProductByMasterSKU(ctx, "SLATE-SIGNAGE")
	}
	return product, err
}

func (h Handler) vendingSignagePage(w http.ResponseWriter, r *http.Request) {
	product, err := h.signageProduct(r.Context())
	if errors.Is(err, commerce.ErrNotFound) || err == nil && !product.Active {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.commerceError(w, "load signage", err)
		return
	}
	images, err := h.commerce.ListProductImages(r.Context(), product.ID)
	if err != nil {
		h.commerceError(w, "load signage images", err)
		return
	}
	data := signagePageData(product, images)
	data.Account = h.accountView(w, r)
	h.renderComponent(w, r, http.StatusOK, templates.VendingSignagePage(data))
}

func signagePageData(product commerce.Product, images []commerce.ProductImage) templates.SignagePageData {
	data := templates.SignagePageData{}
	// Prefer explicit metadata, retaining the two existing catalog conventions.
	for _, addon := range product.Addons {
		var metadata struct {
			Role string `json:"role"`
		}
		if json.Unmarshal([]byte(addon.OptionsJSON), &metadata) == nil && metadata.Role == "stand" {
			data.StandID = strconv.FormatInt(addon.ID, 10)
			data.StandActive = addon.Active
			break
		}
	}
	if data.StandID == "" {
		for _, addon := range product.Addons {
			if addon.SKU == "SLATE-STAND" || addon.SKU == "wooden-stand" {
				data.StandID = strconv.FormatInt(addon.ID, 10)
				data.StandActive = addon.Active
				break
			}
		}
	}
	for _, sku := range product.SKUs {
		option := templates.SignageOption{ID: strconv.FormatInt(sku.ID, 10), Name: sku.Name, Active: sku.Active}
		config, _ := json.Marshal(signagePreviewConfig(sku.OptionsJSON))
		option.ConfigJSON = string(config)
		option.Selected = sku.Active && !data.Available
		if option.Selected {
			data.Available = true
		}
		for _, image := range images {
			if image.SKUID != sku.ID || image.ProductID != product.ID {
				continue
			}
			src := "/media/products/" + url.PathEscape(image.Filename)
			if image.AddonSKUID == 0 {
				option.ImageURL = src
			} else if strconv.FormatInt(image.AddonSKUID, 10) == data.StandID {
				option.StandImageURL = src
			}
		}
		if option.Selected {
			data.ImageURL = option.ImageURL
			data.ImageAlt = "Saved photograph of " + option.Name + " without wooden stand"
		}
		data.Options = append(data.Options, option)
	}
	return data
}

type signageArtwork struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type signagePreview struct {
	Width           int            `json:"width"`
	Height          int            `json:"height"`
	Background      string         `json:"background"`
	StandBackground string         `json:"stand_background"`
	Artwork         signageArtwork `json:"artwork"`
}

func signagePreviewConfig(options string) signagePreview {
	var metadata struct {
		Size    string          `json:"size"`
		Preview json.RawMessage `json:"preview"`
	}
	// Invalid metadata is treated as absent, never partially trusted.
	if json.Unmarshal([]byte(options), &metadata) != nil {
		metadata.Size = ""
		metadata.Preview = nil
	}
	config := signagePreview{
		Width: 1200, Height: 1200,
		Artwork: signageArtwork{X: 0.1, Y: 0.1, Width: 0.8, Height: 0.8},
	}
	switch metadata.Size {
	case "12x8", "9x6":
		config.Height = 800
	case "8x4":
		config.Height = 600
	}
	var preview struct {
		Width           int             `json:"width"`
		Height          int             `json:"height"`
		Background      string          `json:"background"`
		StandBackground string          `json:"stand_background"`
		Artwork         *signageArtwork `json:"artwork"`
	}
	if json.Unmarshal(metadata.Preview, &preview) != nil {
		return config
	}
	// Bound canvas allocation and reject incomplete dimension pairs.
	if preview.Width >= 100 && preview.Width <= 2400 && preview.Height >= 100 && preview.Height <= 2400 {
		config.Width, config.Height = preview.Width, preview.Height
	}
	config.Background = signageBackgroundPath(preview.Background)
	config.StandBackground = signageBackgroundPath(preview.StandBackground)
	if a := preview.Artwork; a != nil && a.X >= 0 && a.Y >= 0 && a.Width > 0 && a.Height > 0 &&
		a.X+a.Width <= 1 && a.Y+a.Height <= 1 {
		config.Artwork = *a
	}
	return config
}

func signageBackgroundPath(value string) string {
	// Only same-origin static images are supported. Reject encoded paths,
	// queries and traversal rather than letting the browser normalize them.
	if !strings.HasPrefix(value, "/static/images/") || strings.ContainsAny(value, "%\\?#") ||
		strings.ContainsAny(value, "\x00\r\n\t") || path.Clean(value) != value {
		return ""
	}
	parsed, err := url.Parse(value)
	if err != nil || parsed.Host != "" || parsed.Scheme != "" || parsed.Path != value {
		return ""
	}
	return value
}
