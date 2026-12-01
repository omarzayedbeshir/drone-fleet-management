-- Preserve the existing default; fleet managers can opt out of all future external LLM calls.
ALTER TABLE organisations ADD COLUMN ai_enabled boolean NOT NULL DEFAULT true;
