-- Reconcile Ali's Sprint 3 schema with the existing condition-alert IDs.
-- Source: origin/Ali-Sprint3-Maintenance-Alerts (bced3dc). Do not also apply
-- that branch's competing 000016 CREATE TABLE maintenance_alerts migration.
ALTER TABLE maintenance_alerts DROP CONSTRAINT maintenance_alerts_severity_check;
ALTER TABLE maintenance_alerts ADD CHECK (severity IN ('warning','critical','emergency'));
ALTER TABLE maintenance_alerts ALTER COLUMN code SET DEFAULT 'manual:'||gen_random_uuid()::text;
ALTER TABLE maintenance_alerts ALTER COLUMN message SET DEFAULT '';
ALTER TABLE maintenance_alerts ADD COLUMN title text NOT NULL DEFAULT '';
ALTER TABLE maintenance_alerts ADD COLUMN description text NOT NULL DEFAULT '';
ALTER TABLE maintenance_alerts ADD COLUMN status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','acknowledged','resolved'));
ALTER TABLE maintenance_alerts ADD COLUMN escalation_level smallint NOT NULL DEFAULT 0 CHECK (escalation_level BETWEEN 0 AND 2);
ALTER TABLE maintenance_alerts ADD COLUMN acknowledged_at timestamptz;
ALTER TABLE maintenance_alerts ADD COLUMN acknowledged_by uuid;
ALTER TABLE maintenance_alerts ADD COLUMN escalated_at timestamptz;
ALTER TABLE maintenance_alerts ADD CHECK ((acknowledged_at IS NULL) = (acknowledged_by IS NULL));
ALTER TABLE maintenance_alerts ADD CHECK (status <> 'acknowledged' OR acknowledged_at IS NOT NULL);
-- Suppress change notifications/audits for this metadata-only backfill.
ALTER TABLE maintenance_alerts DISABLE TRIGGER maintenance_alert_audit;
UPDATE maintenance_alerts SET title=left(message,200),description=message,
 status=CASE WHEN resolved_at IS NULL THEN 'open' ELSE 'resolved' END;
ALTER TABLE maintenance_alerts ENABLE TRIGGER maintenance_alert_audit;
CREATE INDEX maintenance_alerts_open_idx ON maintenance_alerts(organisation_id,created_at) WHERE status='open';
ALTER TABLE maintenance_notifications DROP CONSTRAINT maintenance_notifications_recipient_id_alert_id_key;
ALTER TABLE maintenance_notifications ADD COLUMN escalation_level smallint NOT NULL DEFAULT 0 CHECK (escalation_level BETWEEN 0 AND 2);
ALTER TABLE maintenance_notifications ADD UNIQUE(recipient_id,alert_id,escalation_level);

CREATE FUNCTION normalize_maintenance_alert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='INSERT' THEN
  IF NEW.code LIKE 'manual:%' THEN NEW.message := NEW.title || CASE WHEN NEW.description='' THEN '' ELSE ': '||NEW.description END;
  ELSE NEW.title := left(NEW.message,200); NEW.description := NEW.message; END IF;
 END IF;
 IF NEW.resolved_at IS NOT NULL THEN NEW.status := 'resolved';
 ELSIF NEW.status='resolved' THEN NEW.resolved_at := clock_timestamp(); END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER maintenance_alert_normalize BEFORE INSERT OR UPDATE ON maintenance_alerts FOR EACH ROW EXECUTE FUNCTION normalize_maintenance_alert();

CREATE OR REPLACE FUNCTION maintenance_alert_changed() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE principal uuid := COALESCE(NULLIF(current_setting('aerosync.actor_id',true),'')::uuid,'00000000-0000-0000-0000-000000000000'); old_status text;
BEGIN
 INSERT INTO audit_events(organisation_id,actor_id,resource_type,resource_id,action,before_data,after_data)
 VALUES(NEW.organisation_id,principal,'maintenance_alert',NEW.id,
  CASE WHEN TG_OP='INSERT' THEN 'created' ELSE 'updated' END,
  CASE WHEN TG_OP='INSERT' THEN NULL ELSE to_jsonb(OLD) END,
  to_jsonb(NEW)||jsonb_build_object('actor_type',CASE WHEN principal='00000000-0000-0000-0000-000000000000'::uuid THEN 'system' ELSE 'user' END));
 IF TG_OP='INSERT' OR NEW.escalation_level>OLD.escalation_level THEN
  INSERT INTO maintenance_notifications(organisation_id,recipient_id,drone_id,alert_id,message,severity,escalation_level)
  SELECT NEW.organisation_id,u.id,NEW.drone_id,NEW.id,
   CASE WHEN NEW.escalation_level=0 THEN NEW.message ELSE 'Escalation '||NEW.escalation_level||': '||NEW.message END,
   NEW.severity,NEW.escalation_level FROM users u
  WHERE u.organisation_id=NEW.organisation_id AND u.is_active
   AND (u.role IN ('fleet_manager','maintenance_technician') OR (NEW.severity IN ('critical','emergency') AND u.role='pilot'))
  ON CONFLICT(recipient_id,alert_id,escalation_level) DO NOTHING;
 END IF;
 -- Producer alerts participate in the same grounding and cancellation workflow.
 IF TG_OP='INSERT' AND NEW.code LIKE 'manual:%' AND NEW.severity IN ('critical','emergency') AND NEW.resolved_at IS NULL THEN
  SELECT status INTO old_status FROM drones WHERE organisation_id=NEW.organisation_id AND id=NEW.drone_id FOR UPDATE;
  IF old_status<>'grounded' THEN
   UPDATE drones SET status='grounded' WHERE organisation_id=NEW.organisation_id AND id=NEW.drone_id;
   INSERT INTO audit_events(organisation_id,actor_id,resource_type,resource_id,action,before_data,after_data)
   VALUES(NEW.organisation_id,principal,'drone',NEW.drone_id,'maintenance_grounded',jsonb_build_object('status',old_status),jsonb_build_object('status','grounded','reason','maintenance_alert'));
  END IF;
 END IF;
 RETURN NEW;
END;
$$;
CREATE OR REPLACE FUNCTION evaluate_drone_maintenance(tenant uuid, aircraft uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE d drones; codes text[] := '{}'; flag text;
BEGIN
 SELECT * INTO d FROM drones WHERE organisation_id=tenant AND id=aircraft FOR UPDATE;
 IF NOT FOUND THEN RETURN; END IF;
 IF d.maintenance_due_seconds IS NOT NULL AND d.flight_time_seconds >= d.maintenance_due_seconds THEN
  codes := array_append(codes,'flight_hours');
  INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
  VALUES(tenant,aircraft,'flight_hours','warning','Flight-hour service threshold reached') ON CONFLICT DO NOTHING;
 END IF;
 IF d.battery_cycles_source <> 'unknown' AND d.battery_rated_cycles IS NOT NULL
    AND d.battery_cycles::numeric >= d.battery_rated_cycles::numeric*d.battery_alert_fraction THEN
  codes := array_append(codes,'battery_cycles');
  INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
  VALUES(tenant,aircraft,'battery_cycles','warning','Battery cycle threshold reached') ON CONFLICT DO NOTHING;
 END IF;
 FOREACH flag IN ARRAY d.fault_flags LOOP
  codes := array_append(codes,'fault:'||flag);
  INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
  VALUES(tenant,aircraft,'fault:'||flag,'critical','Telemetry fault: '||flag) ON CONFLICT DO NOTHING;
 END LOOP;
 SELECT codes || COALESCE(array_agg('issue:'||id::text),'{}') INTO codes
 FROM maintenance_issues WHERE organisation_id=tenant AND drone_id=aircraft AND resolved_at IS NULL;
 INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
 SELECT tenant,aircraft,'issue:'||id::text,severity,description FROM maintenance_issues
 WHERE organisation_id=tenant AND drone_id=aircraft AND resolved_at IS NULL ON CONFLICT DO NOTHING;
 UPDATE maintenance_alerts SET resolved_at=clock_timestamp()
 WHERE organisation_id=tenant AND drone_id=aircraft AND resolved_at IS NULL AND code NOT LIKE 'manual:%' AND NOT(code=ANY(codes));
 IF (SELECT status FROM drones WHERE organisation_id=tenant AND id=aircraft) <> 'grounded' AND EXISTS(SELECT 1 FROM maintenance_alerts WHERE organisation_id=tenant AND drone_id=aircraft AND severity IN ('critical','emergency') AND resolved_at IS NULL) THEN
  UPDATE drones SET status='grounded' WHERE organisation_id=tenant AND id=aircraft;
  INSERT INTO audit_events(organisation_id,actor_id,resource_type,resource_id,action,before_data,after_data)
  VALUES(tenant,'00000000-0000-0000-0000-000000000000','drone',aircraft,'maintenance_grounded',
   jsonb_build_object('status',d.status),jsonb_build_object('status','grounded','actor_type','system'));
 END IF;
END;
$$;

CREATE TABLE battery_retirements (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organisation_id uuid NOT NULL REFERENCES organisations(id) ON DELETE CASCADE,
    drone_id uuid NOT NULL,
    battery_serial text NOT NULL CHECK (battery_serial=btrim(battery_serial) AND char_length(battery_serial) BETWEEN 1 AND 200),
    cycles_at_retirement bigint NOT NULL CHECK (cycles_at_retirement>=0),
    rated_cycles bigint CHECK (rated_cycles IS NULL OR rated_cycles>0),
    reason text NOT NULL CHECK (char_length(btrim(reason)) BETWEEN 5 AND 1000),
    retired_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    retired_by uuid NOT NULL,
    FOREIGN KEY (organisation_id,drone_id) REFERENCES drones(organisation_id,id) DEFERRABLE INITIALLY DEFERRED,
    UNIQUE (organisation_id,battery_serial)
);
CREATE INDEX battery_retirements_drone_idx ON battery_retirements(organisation_id,drone_id,retired_at DESC);

CREATE TRIGGER battery_retirements_immutable BEFORE UPDATE OR DELETE ON battery_retirements FOR EACH ROW EXECUTE FUNCTION protect_audit_events();
CREATE TRIGGER battery_retirements_no_truncate BEFORE TRUNCATE ON battery_retirements FOR EACH STATEMENT EXECUTE FUNCTION prevent_audit_events_truncate();
