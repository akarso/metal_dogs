-- Tee colour on designs, versions and order snapshots; ink on generation jobs (C8, ADR-0010).
-- NULL means "written before C8" and reads as black tee / white ink. The version and
-- snapshot append-only triggers list frozen columns by name, so both are replaced below
-- with tee_colour added: it is set on insert and never changes.
-- Tracked as plugin:metaldogs:020_tee_colour_and_ink.sql
ALTER TABLE metaldogs_designs
    ADD COLUMN tee_colour text NULL CHECK (tee_colour IN ('black', 'white'));

ALTER TABLE metaldogs_generation_jobs
    ADD COLUMN ink text NULL CHECK (ink IN ('white', 'black'));

ALTER TABLE metaldogs_design_versions
    ADD COLUMN tee_colour text NULL CHECK (tee_colour IN ('black', 'white'));

ALTER TABLE metaldogs_order_design_snapshots
    ADD COLUMN tee_colour text NULL CHECK (tee_colour IN ('black', 'white'));

-- Same function as 014, plus tee_colour.
CREATE OR REPLACE FUNCTION metaldogs_design_versions_append_only()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.id IS DISTINCT FROM OLD.id
        OR NEW.design_id IS DISTINCT FROM OLD.design_id
        OR NEW.template_id IS DISTINCT FROM OLD.template_id
        OR NEW.template_version IS DISTINCT FROM OLD.template_version
        OR NEW.texts IS DISTINCT FROM OLD.texts
        OR NEW.artwork_asset_id IS DISTINCT FROM OLD.artwork_asset_id
        OR NEW.artwork_checksum IS DISTINCT FROM OLD.artwork_checksum
        OR NEW.provider IS DISTINCT FROM OLD.provider
        OR NEW.model IS DISTINCT FROM OLD.model
        OR NEW.prompt_version IS DISTINCT FROM OLD.prompt_version
        OR NEW.parameters IS DISTINCT FROM OLD.parameters
        OR NEW.approved_at IS DISTINCT FROM OLD.approved_at
        OR NEW.tee_colour IS DISTINCT FROM OLD.tee_colour
    THEN
        RAISE EXCEPTION 'metaldogs_design_versions is append-only (production_* only)'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;

-- Same function as 018, plus tee_colour.
CREATE OR REPLACE FUNCTION metaldogs_order_design_snapshots_immutable()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.order_id IS DISTINCT FROM OLD.order_id
        OR NEW.variant_id IS DISTINCT FROM OLD.variant_id
        OR NEW.design_id IS DISTINCT FROM OLD.design_id
        OR NEW.design_version_id IS DISTINCT FROM OLD.design_version_id
        OR NEW.sku IS DISTINCT FROM OLD.sku
        OR NEW.template_slug IS DISTINCT FROM OLD.template_slug
        OR NEW.template_version IS DISTINCT FROM OLD.template_version
        OR NEW.texts IS DISTINCT FROM OLD.texts
        OR NEW.provider IS DISTINCT FROM OLD.provider
        OR NEW.model IS DISTINCT FROM OLD.model
        OR NEW.prompt_version IS DISTINCT FROM OLD.prompt_version
        OR NEW.artwork_asset_id IS DISTINCT FROM OLD.artwork_asset_id
        OR NEW.artwork_checksum IS DISTINCT FROM OLD.artwork_checksum
        OR NEW.mockup_asset_id IS DISTINCT FROM OLD.mockup_asset_id
        OR NEW.thumbnail_asset_id IS DISTINCT FROM OLD.thumbnail_asset_id
        OR NEW.created_at IS DISTINCT FROM OLD.created_at
        OR NEW.tee_colour IS DISTINCT FROM OLD.tee_colour
    THEN
        RAISE EXCEPTION 'metaldogs_order_design_snapshots is append-only (production_* only)'
            USING ERRCODE = 'check_violation';
    END IF;
    IF (OLD.production_asset_id IS NOT NULL OR OLD.production_checksum IS NOT NULL)
        AND (
            NEW.production_asset_id IS DISTINCT FROM OLD.production_asset_id
            OR NEW.production_checksum IS DISTINCT FROM OLD.production_checksum
        )
    THEN
        RAISE EXCEPTION 'metaldogs_order_design_snapshots production already set'
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NEW;
END;
$$;
