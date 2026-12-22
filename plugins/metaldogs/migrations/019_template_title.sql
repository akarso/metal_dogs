-- Display title per language (S1). Only pl is required by the domain.
-- Tracked as plugin:metaldogs:019_template_title.sql
ALTER TABLE metaldogs_templates
    ADD COLUMN title jsonb NOT NULL DEFAULT '{}'::jsonb;
