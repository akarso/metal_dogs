package metaldogs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/akarso/shopanda/pkg/extapi"
	"github.com/akarso/shopanda/pkg/pluginsdk"
	"github.com/akarso/shopanda/plugins/metaldogs/domain"
	"github.com/akarso/shopanda/plugins/metaldogs/ports"
)

const (
	cartValidateTimeout = 5 * time.Second
	customTeeSlug       = "mdogs-tee"
)

var errUnexpectedCartPayload = errors.New("metaldogs: cart.validate payload is not a cart")

func registerCartValidation(hooks pluginsdk.HookAPI, p *Plugin) error {
	if hooks == nil {
		return fmt.Errorf("metaldogs plugin: cart validation: hooks not configured")
	}
	if p == nil {
		return fmt.Errorf("metaldogs plugin: cart validation: plugin not configured")
	}
	return hooks.Register(extapi.HookCartValidate, 100, p.onCartValidate)
}

// onCartValidate blocks custom-tee lines that may not be sold (rules in validateDesignLine).
// Any check added here, or in validateDesignLine, must also run in Place before AddItem: a check
// that blocks only here reaches the add-to-cart shopper as 503 "try again", because the SDK cannot
// yet recognise the cart's blocked-validation error (CR-55, deferred).
func (p *Plugin) onCartValidate(hctx *extapi.HookContext) error {
	if hctx == nil {
		return nil
	}
	raw, ok := hctx.Get("cart")
	if !ok || raw == nil {
		return nil
	}
	current, err := cartFromValidatePayload(raw)
	if err != nil {
		if p != nil && p.host != nil && p.host.Logger() != nil {
			p.host.Logger().Error("metaldogs.cart.validate.payload", err, map[string]interface{}{
				"hook": "cart.validate",
			})
		}
		return err
	}
	if current == nil || len(current.Items) == 0 {
		return nil
	}
	if p == nil || p.host == nil {
		return fmt.Errorf("metaldogs: cart catalog is not wired")
	}
	catalog, ok := p.host.Catalog()
	if !ok || catalog == nil {
		return fmt.Errorf("metaldogs: cart catalog is not wired")
	}
	ctx, cancel := context.WithTimeout(context.Background(), cartValidateTimeout)
	defer cancel()
	variantIDs := make([]string, len(current.Items))
	for i, item := range current.Items {
		variantIDs[i] = item.VariantID
	}
	found, err := catalog.FindVariants(ctx, variantIDs)
	if err != nil {
		return err
	}
	tees, unknown := splitTeeLines(current.Items, found)
	if len(tees) == 0 && len(unknown) == 0 {
		return nil
	}
	port, ok := p.host.Cart()
	if !ok || port == nil {
		return fmt.Errorf("metaldogs: cart port is not wired")
	}
	persisted, stored, err := persistedLineQuantities(ctx, port, current.ID, current.CustomerID)
	if err != nil {
		return err
	}
	watched := make(map[string]struct{}, len(tees)+len(unknown))
	for id := range tees {
		watched[id] = struct{}{}
	}
	for id := range unknown {
		watched[id] = struct{}{}
	}
	scope := teeLinesToValidate(current.Items, persisted, stored, watched)
	now := time.Now().UTC()
	if p.designs != nil && p.designs.Clock != nil {
		now = p.designs.Clock.Now().UTC()
	}
	for _, item := range current.Items {
		if _, ok := scope[item.VariantID]; !ok {
			continue
		}
		if _, ok := unknown[item.VariantID]; ok {
			hctx.AppendValidationError(productUnavailableIssue(item.VariantID))
			continue
		}
		designID, present := lineDesignID(item)
		if id, ok := pendingLineDesign(hctx, item.VariantID); ok {
			designID, present = id, true
		}
		var foundDesign domain.Design
		known := false
		if present && p.designs != nil && p.designs.Designs != nil {
			foundDesign, known, err = p.designs.Designs.GetByID(ctx, designID)
			if err != nil {
				return err
			}
		}
		issue, blocked := designCartIssue(now, item.VariantID, variantSKU(found, item.VariantID), designID, present, foundDesign, known)
		if blocked {
			hctx.AppendValidationError(issue)
		}
	}
	return nil
}

func cartFromValidatePayload(raw any) (*extapi.CartView, error) {
	if raw == nil {
		return nil, nil
	}
	current, ok := raw.(*extapi.CartView)
	if !ok {
		return nil, errUnexpectedCartPayload
	}
	return current, nil
}

func splitTeeLines(items []extapi.CartLineView, found map[string]*extapi.CatalogVariant) (match, unknown map[string]struct{}) {
	match = map[string]struct{}{}
	unknown = map[string]struct{}{}
	for _, item := range items {
		switch extapi.ClassifyProductSlug(found[item.VariantID], customTeeSlug) {
		case extapi.ProductSlugMatch:
			match[item.VariantID] = struct{}{}
		case extapi.ProductSlugOther:
		default:
			unknown[item.VariantID] = struct{}{}
		}
	}
	return match, unknown
}

// variantSKU is the SKU of a looked-up variant, "" when it was not found.
func variantSKU(found map[string]*extapi.CatalogVariant, variantID string) string {
	if v := found[variantID]; v != nil {
		return v.SKU
	}
	return ""
}

func productUnavailableIssue(variantID string) extapi.CartValidationIssue {
	return extapi.CartValidationIssue{
		VariantID: variantID,
		Code:      ports.ProductUnavailableCode,
		Message:   "product is not available",
	}
}

func pendingLineDesign(hctx *extapi.HookContext, variantID string) (string, bool) {
	if hctx == nil {
		return "", false
	}
	raw, ok := hctx.Get("pending_line")
	if !ok || raw == nil {
		return "", false
	}
	pending, ok := raw.(*extapi.PendingCartLine)
	if !ok || pending == nil || pending.VariantID != variantID {
		return "", false
	}
	return lineDesignID(extapi.CartLineView{Extensions: pending.Extensions})
}

func persistedLineQuantities(ctx context.Context, port pluginsdk.CartPort, cartID, customerID string) (map[string]int, bool, error) {
	cartID = strings.TrimSpace(cartID)
	if cartID == "" {
		return map[string]int{}, false, nil
	}
	stored, err := port.Get(ctx, cartID, customerID)
	if err != nil {
		if pluginsdk.IsNotFound(err) {
			return map[string]int{}, false, nil
		}
		return nil, false, err
	}
	if stored == nil {
		return map[string]int{}, false, nil
	}
	qty := make(map[string]int, len(stored.Items))
	for _, item := range stored.Items {
		qty[item.VariantID] = item.Quantity
	}
	return qty, true, nil
}

func lineDesignID(line extapi.CartLineView) (string, bool) {
	for _, value := range line.Extensions {
		if value.Code != ports.DesignIDFieldCode {
			continue
		}
		id, _ := value.Value.(string)
		id = strings.TrimSpace(id)
		if id == "" {
			return "", false
		}
		return id, true
	}
	return "", false
}

func designCartIssue(now time.Time, variantID, sku, designID string, present bool, d domain.Design, found bool) (extapi.CartValidationIssue, bool) {
	issue, blocked := validateDesignLine(designLineInput{
		Now: now, DesignID: designID, Present: present, Design: d, Found: found, VariantSKU: sku,
	})
	if !blocked {
		return extapi.CartValidationIssue{}, false
	}
	return extapi.CartValidationIssue{VariantID: variantID, Code: issue.Code, Message: issue.Message}, true
}

func teeLinesToValidate(proposed []extapi.CartLineView, persisted map[string]int, persistedFound bool, tees map[string]struct{}) map[string]struct{} {
	if len(tees) == 0 {
		return nil
	}
	proposedQty := make(map[string]int, len(proposed))
	for _, item := range proposed {
		proposedQty[item.VariantID] = item.Quantity
	}
	changed := !persistedFound
	if persistedFound {
		if len(proposedQty) != len(persisted) {
			changed = true
		} else {
			for id, qty := range proposedQty {
				if persisted[id] != qty {
					changed = true
					break
				}
			}
		}
	}
	out := make(map[string]struct{})
	for id := range tees {
		if _, onLine := proposedQty[id]; !onLine {
			continue
		}
		if changed && persistedFound && persisted[id] == proposedQty[id] {
			continue
		}
		out[id] = struct{}{}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
