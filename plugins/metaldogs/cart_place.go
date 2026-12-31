package metaldogs

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/akarso/shopanda/pkg/extapi"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/pkg/storefrontsession"
	"github.com/akarso/shopanda/plugins/metaldogs/application"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

const cartPagePath = "/cart"

// Place adds one custom-tee line through Host.Cart and Host.Catalog.
// Reads use the request context. WithPluginWrite covers only AddItem.
// The design's tee colour must match the variant's (read from its SKU).
func (p *Plugin) Place(ctx context.Context, w http.ResponseWriter, r *http.Request, variantID string, design domain.Design) (string, error) {
	designID := design.ID
	if p == nil || p.host == nil {
		return "", cartUnavailable(nil)
	}
	catalog, ok := p.host.Catalog()
	if !ok || catalog == nil {
		return "", cartUnavailable(nil)
	}
	port, ok := p.host.Cart()
	if !ok || port == nil {
		return "", cartUnavailable(nil)
	}
	variant, class, err := findTeeVariant(ctx, catalog, variantID)
	if err != nil {
		return "", cartPlaceErr(err)
	}
	switch class {
	case extapi.ProductSlugMatch:
	case extapi.ProductSlugOther:
		return "", &application.DesignError{Code: application.DesignErrUnprocessable, Message: "variant is not part of the custom tee"}
	default:
		return "", &application.DesignError{Code: application.DesignErrUnprocessable, Message: "product is not available"}
	}
	// Refused before the cart is touched; cart.validate refuses the same (design_mismatch).
	if msg := domain.TeeLineRefusal(variant.SKU, design.TeeColour); msg != "" {
		return "", &application.DesignError{Code: application.DesignErrDesignMismatch, Message: msg}
	}
	cart, err := port.EnsureStorefrontCart(ctx, w, r, "")
	if err != nil {
		return "", cartPortErr(err)
	}
	if cart == nil || strings.TrimSpace(cart.ID) == "" {
		return "", cartUnavailable(nil)
	}
	for _, line := range cart.Items {
		if line.VariantID != variantID {
			continue
		}
		existing, has := lineDesignID(line)
		if has && existing == designID {
			finishGuestCookie(w, r, cart)
			return cartPagePath, nil
		}
		return "", &application.DesignError{Code: application.DesignErrConflict, Message: "conflict"}
	}
	extensions := []pluginsdk.CartExtensionValue{{Code: ports.DesignIDFieldCode, Value: designID}}
	if label := designLabel(design); label != "" {
		extensions = append(extensions, pluginsdk.CartExtensionValue{Code: ports.DesignLabelFieldCode, Value: label})
	}
	writeCtx := p.host.WithPluginWrite(ctx, PluginName, ports.DesignIDFieldCode, ports.DesignLabelFieldCode)
	if err := port.AddItem(writeCtx, cart.ID, cart.CustomerID, variantID, 1, pluginsdk.CartAddItemOpts{
		Extensions: extensions,
		UpdatedBy:  cartLineActor(cart.CustomerID),
	}); err != nil {
		// Classify before a discard, which would make the cart look gone.
		placeErr := addItemErr(ctx, port, cart, variantID, err)
		if len(cart.Items) == 0 && strings.TrimSpace(cart.CustomerID) == "" {
			discardCtx, cancel := context.WithTimeout(context.Background(), cartValidateTimeout)
			defer cancel()
			if derr := port.DiscardEmptyGuestCart(discardCtx, w, r, cart.ID); derr != nil {
				log.Printf("metaldogs.cart.discard_failed cart_id=%s: %v (after add: %v)", cart.ID, derr, err)
			}
		}
		return "", placeErr
	}
	finishGuestCookie(w, r, cart)
	return cartPagePath, nil
}

// designLabel is the cart-line label: the design's dog name, "" when there is none.
// A name over the field's limit is cut, a safeguard only: templates refuse a longer dog name.
func designLabel(d domain.Design) string {
	name := []rune(domain.NormalizeText(d.Texts["dog_name"]))
	if len(name) > designLabelMaxRunes {
		name = name[:designLabelMaxRunes]
	}
	return strings.TrimSpace(string(name))
}

// cartPortErr maps an EnsureStorefrontCart failure. A missing cart is not a missing design, so it is
// unavailable (the page offers another try) rather than not_found (the page drops the design).
func cartPortErr(err error) error {
	if pluginsdk.IsNotFound(err) {
		return cartUnavailable(err)
	}
	return cartPlaceErr(err)
}

// addItemErr maps an AddItem failure. AddItem's not-found also covers a variant deleted since the
// catalog read and a cart line whose product row is gone; a re-read tells those (unprocessable,
// a retry does not help; logged, since an operator may have data to fix) from a cart that is gone
// or cannot be read (unavailable; the HTTP layer logs the cause).
func addItemErr(ctx context.Context, port pluginsdk.CartPort, cart *extapi.CartView, variantID string, err error) error {
	if !pluginsdk.IsNotFound(err) {
		return cartPlaceErr(err)
	}
	view, gerr := port.Get(ctx, cart.ID, cart.CustomerID)
	if gerr != nil {
		return cartUnavailable(fmt.Errorf("%w (re-read cart: %v)", err, gerr))
	}
	if view == nil {
		return cartUnavailable(err)
	}
	log.Printf("metaldogs.cart.add_refused cart_id=%s variant_id=%s: %v", cart.ID, variantID, err)
	return &application.DesignError{Code: application.DesignErrUnprocessable, Message: "product is not available", Cause: err}
}

// findTeeVariant looks the variant up; it is non-nil when the class is ProductSlugMatch.
func findTeeVariant(ctx context.Context, catalog pluginsdk.CatalogPort, variantID string) (*extapi.CatalogVariant, extapi.ProductSlugClass, error) {
	found, err := catalog.FindVariants(ctx, []string{variantID})
	if err != nil {
		return nil, extapi.ProductSlugUnknown, err
	}
	variant := found[strings.TrimSpace(variantID)]
	return variant, extapi.ClassifyProductSlug(variant, customTeeSlug), nil
}

func finishGuestCookie(w http.ResponseWriter, r *http.Request, cart *extapi.CartView) {
	if w == nil || cart == nil || strings.TrimSpace(cart.CustomerID) != "" || strings.TrimSpace(cart.ID) == "" {
		return
	}
	storefrontsession.SetCartCookie(w, r, cart.ID)
}

func cartUnavailable(err error) error {
	return &application.DesignError{Code: application.DesignErrUnavailable, Message: "cart unavailable", Cause: err}
}

func cartPlaceErr(err error) error {
	if err == nil {
		return nil
	}
	var de *application.DesignError
	if errors.As(err, &de) {
		return err
	}
	switch {
	case pluginsdk.IsNotFound(err):
		return &application.DesignError{Code: application.DesignErrNotFound, Message: "not found", Cause: err}
	case pluginsdk.IsConflict(err):
		return &application.DesignError{Code: application.DesignErrConflict, Message: "conflict", Cause: err}
	case pluginsdk.IsValidation(err):
		return &application.DesignError{Code: application.DesignErrUnprocessable, Message: "unprocessable", Cause: err}
	default:
		return cartUnavailable(err)
	}
}

func cartLineActor(customerID string) string {
	if id := strings.TrimSpace(customerID); id != "" {
		return id
	}
	return "guest"
}
