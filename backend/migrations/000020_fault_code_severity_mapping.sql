-- Fault-code severity policy for maintenance alerts.
-- GPS and BATTERY are advisory warnings; MOTOR and unknown fault codes remain
-- critical (fail-safe). Only critical/emergency alerts ground a drone.
--
-- This is a forward-only migration. Do not edit migrations 000016-000018,
-- which may already have been applied in shared environments.

-- Correct existing fault alerts using the same mapping as future evaluations.
UPDATE maintenance_alerts
SET severity = CASE
    WHEN upper(split_part(code, ':', 2)) IN ('GPS', 'BATTERY') THEN 'warning'
    ELSE 'critical'
END
WHERE code LIKE 'fault:%'
  AND resolved_at IS NULL
  AND severity IS DISTINCT FROM CASE
      WHEN upper(split_part(code, ':', 2)) IN ('GPS', 'BATTERY') THEN 'warning'
      ELSE 'critical'
  END;

CREATE OR REPLACE FUNCTION evaluate_drone_maintenance(tenant uuid, aircraft uuid) RETURNS void LANGUAGE plpgsql AS $$
DECLARE
    d drones;
    codes text[] := '{}';
    flag text;
    flag_severity text;
BEGIN
    SELECT * INTO d
    FROM drones
    WHERE organisation_id=tenant AND id=aircraft
    FOR UPDATE;

    IF NOT FOUND THEN
        RETURN;
    END IF;

    IF d.maintenance_due_seconds IS NOT NULL
       AND d.flight_time_seconds >= d.maintenance_due_seconds THEN
        codes := array_append(codes,'flight_hours');
        INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
        VALUES(tenant,aircraft,'flight_hours','warning','Flight-hour service threshold reached')
        ON CONFLICT DO NOTHING;
    END IF;

    IF d.battery_cycles_source <> 'unknown'
       AND d.battery_rated_cycles IS NOT NULL
       AND d.battery_cycles::numeric >= d.battery_rated_cycles::numeric*d.battery_alert_fraction THEN
        codes := array_append(codes,'battery_cycles');
        INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
        VALUES(tenant,aircraft,'battery_cycles','warning','Battery cycle threshold reached')
        ON CONFLICT DO NOTHING;
    END IF;

    FOREACH flag IN ARRAY d.fault_flags LOOP
        codes := array_append(codes,'fault:'||flag);
        flag_severity := CASE
            WHEN upper(flag) IN ('GPS', 'BATTERY') THEN 'warning'
            ELSE 'critical'
        END;
        INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
        VALUES(tenant,aircraft,'fault:'||flag,flag_severity,'Telemetry fault: '||flag)
        ON CONFLICT (organisation_id,drone_id,code) WHERE resolved_at IS NULL
        DO UPDATE SET severity=EXCLUDED.severity, message=EXCLUDED.message;
    END LOOP;

    SELECT codes || COALESCE(array_agg('issue:'||id::text),'{}') INTO codes
    FROM maintenance_issues
    WHERE organisation_id=tenant AND drone_id=aircraft AND resolved_at IS NULL;

    INSERT INTO maintenance_alerts(organisation_id,drone_id,code,severity,message)
    SELECT tenant,aircraft,'issue:'||id::text,severity,description
    FROM maintenance_issues
    WHERE organisation_id=tenant AND drone_id=aircraft AND resolved_at IS NULL
    ON CONFLICT DO NOTHING;

    UPDATE maintenance_alerts
    SET resolved_at=clock_timestamp()
    WHERE organisation_id=tenant AND drone_id=aircraft
      AND resolved_at IS NULL
      AND code NOT LIKE 'manual:%'
      AND NOT(code=ANY(codes));

    IF (SELECT status FROM drones WHERE organisation_id=tenant AND id=aircraft) <> 'grounded'
       AND EXISTS (
           SELECT 1 FROM maintenance_alerts
           WHERE organisation_id=tenant AND drone_id=aircraft
             AND severity IN ('critical','emergency') AND resolved_at IS NULL
       ) THEN
        UPDATE drones SET status='grounded'
        WHERE organisation_id=tenant AND id=aircraft;

        INSERT INTO audit_events(organisation_id,actor_id,resource_type,resource_id,action,before_data,after_data)
        VALUES(
            tenant,
            '00000000-0000-0000-0000-000000000000',
            'drone',
            aircraft,
            'maintenance_grounded',
            jsonb_build_object('status',d.status),
            jsonb_build_object('status','grounded','actor_type','system')
        );
    END IF;
END;
$$;

-- Re-evaluate existing drones under the explicit mapping.
SELECT evaluate_drone_maintenance(organisation_id,id) FROM drones;
