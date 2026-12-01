ALTER TABLE drones ADD COLUMN maintenance_due_seconds bigint CHECK (maintenance_due_seconds > 0);

CREATE TABLE maintenance_alerts (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 organisation_id uuid NOT NULL REFERENCES organisations(id) ON DELETE CASCADE,
 drone_id uuid NOT NULL,
 code text NOT NULL,
 severity text NOT NULL CHECK (severity IN ('warning','critical')),
 message text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 resolved_at timestamptz,
 FOREIGN KEY (organisation_id,drone_id) REFERENCES drones(organisation_id,id) DEFERRABLE INITIALLY DEFERRED
);
CREATE UNIQUE INDEX maintenance_alert_open_key ON maintenance_alerts(organisation_id,drone_id,code) WHERE resolved_at IS NULL;
CREATE INDEX maintenance_alert_history_idx ON maintenance_alerts(organisation_id,drone_id,created_at DESC);
CREATE TABLE maintenance_issues (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 organisation_id uuid NOT NULL REFERENCES organisations(id) ON DELETE CASCADE,
 drone_id uuid NOT NULL,
 reporter_id uuid NOT NULL,
 description text NOT NULL CHECK (char_length(description) BETWEEN 5 AND 2000),
 severity text NOT NULL CHECK (severity IN ('warning','critical')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 resolved_at timestamptz,
 FOREIGN KEY (organisation_id,drone_id) REFERENCES drones(organisation_id,id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX maintenance_issue_history_idx ON maintenance_issues(organisation_id,drone_id,created_at DESC);
CREATE TABLE maintenance_services (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 organisation_id uuid NOT NULL REFERENCES organisations(id) ON DELETE CASCADE,
 drone_id uuid NOT NULL,
 technician_id uuid NOT NULL,
 summary text NOT NULL CHECK (char_length(summary) BETWEEN 5 AND 2000),
 flight_time_seconds bigint NOT NULL,
 battery_cycles bigint NOT NULL,
 resolved_issue_ids uuid[] NOT NULL DEFAULT '{}',
 released_grounding boolean NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY (organisation_id,drone_id) REFERENCES drones(organisation_id,id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX maintenance_service_history_idx ON maintenance_services(organisation_id,drone_id,created_at DESC);
CREATE TRIGGER maintenance_services_immutable BEFORE UPDATE OR DELETE ON maintenance_services FOR EACH ROW EXECUTE FUNCTION protect_audit_events();
CREATE TRIGGER maintenance_services_no_truncate BEFORE TRUNCATE ON maintenance_services FOR EACH STATEMENT EXECUTE FUNCTION prevent_audit_events_truncate();
CREATE TABLE maintenance_notifications (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 organisation_id uuid NOT NULL REFERENCES organisations(id) ON DELETE CASCADE,
 recipient_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 drone_id uuid NOT NULL,
 alert_id uuid NOT NULL REFERENCES maintenance_alerts(id) ON DELETE CASCADE,
 message text NOT NULL,
 severity text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 read_at timestamptz,
 UNIQUE (recipient_id,alert_id)
);
CREATE INDEX maintenance_notification_inbox_idx ON maintenance_notifications(organisation_id,recipient_id,created_at DESC);

-- Automated audit entries use an explicit system principal, never a human ID.
CREATE FUNCTION maintenance_alert_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO audit_events(organisation_id,actor_id,resource_type,resource_id,action,before_data,after_data)
 VALUES(NEW.organisation_id,'00000000-0000-0000-0000-000000000000','maintenance_alert',NEW.id,
  CASE WHEN TG_OP='INSERT' THEN 'created' ELSE 'updated' END,
  CASE WHEN TG_OP='INSERT' THEN NULL ELSE to_jsonb(OLD) END,
  to_jsonb(NEW)||jsonb_build_object('actor_type','system'));
 IF TG_OP='INSERT' THEN
  INSERT INTO maintenance_notifications(organisation_id,recipient_id,drone_id,alert_id,message,severity)
  SELECT NEW.organisation_id,u.id,NEW.drone_id,NEW.id,NEW.message,NEW.severity FROM users u
  WHERE u.organisation_id=NEW.organisation_id AND u.is_active
   AND (u.role IN ('fleet_manager','maintenance_technician') OR (NEW.severity='critical' AND u.role='pilot'));
 END IF;
 RETURN NEW;
END;
$$;
CREATE TRIGGER maintenance_alert_audit AFTER INSERT OR UPDATE ON maintenance_alerts FOR EACH ROW EXECUTE FUNCTION maintenance_alert_changed();

-- Runs while the caller owns the drone row lock. This also covers telemetry,
-- manual cycle baselines and rating changes from every existing entry point.
CREATE FUNCTION evaluate_drone_maintenance(tenant uuid, aircraft uuid) RETURNS void LANGUAGE plpgsql AS $$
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
 WHERE organisation_id=tenant AND drone_id=aircraft AND resolved_at IS NULL AND NOT(code=ANY(codes));
 IF d.status <> 'grounded' AND EXISTS(SELECT 1 FROM maintenance_alerts WHERE organisation_id=tenant AND drone_id=aircraft AND severity='critical' AND resolved_at IS NULL) THEN
  UPDATE drones SET status='grounded' WHERE organisation_id=tenant AND id=aircraft;
  INSERT INTO audit_events(organisation_id,actor_id,resource_type,resource_id,action,before_data,after_data)
  VALUES(tenant,'00000000-0000-0000-0000-000000000000','drone',aircraft,'maintenance_grounded',
   jsonb_build_object('status',d.status),jsonb_build_object('status','grounded','actor_type','system'));
 END IF;
END;
$$;
CREATE FUNCTION drone_maintenance_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 PERFORM evaluate_drone_maintenance(NEW.organisation_id,NEW.id);
 RETURN NEW;
END;
$$;
CREATE TRIGGER drones_evaluate_maintenance AFTER INSERT OR UPDATE OF flight_time_seconds,battery_cycles,battery_cycles_source,battery_rated_cycles,battery_alert_fraction,fault_flags,maintenance_due_seconds ON drones
 FOR EACH ROW EXECUTE FUNCTION drone_maintenance_changed();
SELECT evaluate_drone_maintenance(organisation_id,id) FROM drones;
