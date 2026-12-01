-- Keep previously applied migration names/checksums unchanged. Existing costs are unknown.
ALTER TABLE maintenance_services ADD COLUMN cost_minor bigint,
 ADD COLUMN cost_currency text,
 ADD CONSTRAINT maintenance_service_cost_valid CHECK (
 (cost_minor IS NULL AND cost_currency IS NULL) OR
 (cost_minor IS NOT NULL AND cost_minor BETWEEN 0 AND 1000000000000 AND cost_currency IS NOT NULL AND cost_currency ~ '^[A-Z]{3}$')
 );
