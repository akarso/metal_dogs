package ports

// DesignIDFieldCode is the cart-line extension written only by the add-to-cart route.
const DesignIDFieldCode = "metaldogs.design_id"

// DesignLabelFieldCode is the cart-line field with the design's dog name (S5): public, so the
// cart page, order pages and email show it ("Projekt: Burek"). Written with the design id.
const DesignLabelFieldCode = "metaldogs.design_label"

// Cart-validation issue codes. Level stays empty so a reported issue blocks that line.
const (
	DesignRequiredCode    = "metaldogs.design_required"
	DesignNotApprovedCode = "metaldogs.design_not_approved"
	DesignExpiredCode     = "metaldogs.design_expired"
	DesignNotFoundCode    = "metaldogs.design_not_found"
	// ProductUnavailableCode blocks a line whose parent is outside the catalog read scope.
	ProductUnavailableCode = "metaldogs.product_unavailable"
	// DesignMismatchCode blocks a design that does not fit the tee on the line.
	// Today: the variant's tee colour (read from its SKU, E7) is not the design's,
	// or the SKU has no colour.
	// X2 (template-to-product mapping) will use it too.
	DesignMismatchCode = "metaldogs.design_mismatch"
)
