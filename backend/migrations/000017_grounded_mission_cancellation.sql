-- Upcoming means starts_at is strictly after the grounding transition. Running
-- and historical missions are preserved. Cancellation and audit commit together.
CREATE FUNCTION cancel_upcoming_drone_missions(tenant uuid, aircraft uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE cutoff timestamptz := clock_timestamp(); previous missions; cancelled missions;
BEGIN
 FOR previous IN SELECT * FROM missions WHERE organisation_id=tenant
  AND drone_id=aircraft AND cancelled_at IS NULL AND starts_at>cutoff ORDER BY id FOR UPDATE
 LOOP
  UPDATE missions SET cancelled_at=cutoff WHERE id=previous.id AND organisation_id=tenant
   RETURNING * INTO cancelled;
  INSERT INTO audit_events(organisation_id,actor_id,resource_type,resource_id,action,before_data,after_data)
  VALUES(tenant,'00000000-0000-0000-0000-000000000000','mission',previous.id,'cancelled',
   to_jsonb(previous),to_jsonb(cancelled)||jsonb_build_object('actor_type','system','reason','drone_grounded'));
 END LOOP;
END;
$$;
CREATE FUNCTION cancel_grounded_drone_missions() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.status='grounded' AND OLD.status<>'grounded' THEN
  PERFORM cancel_upcoming_drone_missions(NEW.organisation_id,NEW.id);
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER drones_cancel_upcoming_missions AFTER UPDATE OF status ON drones
 FOR EACH ROW EXECUTE FUNCTION cancel_grounded_drone_missions();

-- Bring previously grounded aircraft into the same policy on upgrade.
SELECT cancel_upcoming_drone_missions(organisation_id,id) FROM drones WHERE status='grounded';
