-- Sprint 3: critical alert acknowledgement/escalation and battery retirement history.
ALTER TABLE drones ADD CONSTRAINT drones_organisation_id_unique UNIQUE (organisation_id,id);

CREATE TABLE maintenance_alerts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    organisation_id uuid NOT NULL REFERENCES organisations(id) ON DELETE CASCADE,
    drone_id uuid NOT NULL,
    title text NOT NULL CHECK (title=btrim(title) AND char_length(title) BETWEEN 1 AND 200),
    description text NOT NULL DEFAULT '' CHECK (char_length(description)<=2000),
    severity text NOT NULL CHECK (severity IN ('warning','critical','emergency')),
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','acknowledged','resolved')),
    escalation_level smallint NOT NULL DEFAULT 0 CHECK (escalation_level BETWEEN 0 AND 2),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    acknowledged_at timestamptz,
    acknowledged_by uuid,
    escalated_at timestamptz,
    resolved_at timestamptz,
    FOREIGN KEY (organisation_id, drone_id) REFERENCES drones(organisation_id,id) ON DELETE CASCADE,
    CHECK ((acknowledged_at IS NULL) = (acknowledged_by IS NULL)),
    CHECK (status <> 'acknowledged' OR acknowledged_at IS NOT NULL)
);
CREATE INDEX maintenance_alerts_open_idx ON maintenance_alerts(organisation_id,created_at)
 WHERE status='open';
CREATE INDEX maintenance_alerts_drone_idx ON maintenance_alerts(organisation_id,drone_id,created_at DESC);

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
    FOREIGN KEY (organisation_id,drone_id) REFERENCES drones(organisation_id,id) ON DELETE CASCADE,
    UNIQUE (organisation_id,battery_serial)
);
CREATE INDEX battery_retirements_drone_idx ON battery_retirements(organisation_id,drone_id,retired_at DESC);
