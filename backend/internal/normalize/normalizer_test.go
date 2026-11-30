package normalize

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/telemetry"
)

var now = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

func normalizer() *Normalizer { return &Normalizer{Now: func() time.Time { return now }} }

func base(source string) telemetry.RawRecord {
	return telemetry.RawRecord{
		"source":              source,
		"drone_sn":            "SN-1",
		"observed_at":         "2026-11-30T11:59:00Z",
		"flight_time_seconds": 3600,
		"battery_cycles":      12,
	}
}

func with(r telemetry.RawRecord, kv ...any) telemetry.RawRecord {
	out := telemetry.RawRecord{}
	for k, v := range r {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		k := kv[i].(string)
		if kv[i+1] == nil {
			delete(out, k)
			continue
		}
		out[k] = kv[i+1]
	}
	return out
}

func near(a *float64, want float64) bool { return a != nil && math.Abs(*a-want) < 1e-9 }

func TestSourceNamesAreMapped(t *testing.T) {
	cases := map[string]string{"dji": "dji", "DJI": "dji", "mavlink": "ardupilot", "mavlink_ardupilot": "ardupilot", "ardupilot": "ardupilot", "csv": "csv", "csv_replay": "csv", "replay": "csv"}
	for in, want := range cases {
		s, err := normalizer().Normalize(base(in))
		if err != nil || s.Source != want {
			t.Errorf("source %q = %q, %v; want %q", in, s.Source, err, want)
		}
	}
	for _, bad := range []string{"", "parrot"} {
		if _, err := normalizer().Normalize(base(bad)); err == nil {
			t.Errorf("source %q accepted", bad)
		}
	}
	if _, err := normalizer().Normalize(with(base("dji"), "source", nil, "vendor", "dji")); err != nil {
		t.Errorf("vendor alias rejected: %v", err)
	}
}

func TestTimestampFormats(t *testing.T) {
	want := time.Date(2026, 11, 30, 11, 59, 0, 0, time.UTC)
	cases := map[string]telemetry.RawRecord{
		"RFC 3339":       base("dji"),
		"unix seconds":   with(base("dji"), "observed_at", nil, "timestamp", float64(want.Unix())),
		"unix millis":    with(base("dji"), "observed_at", nil, "timestamp_ms", float64(want.UnixMilli())),
		"time value":     with(base("dji"), "observed_at", want.In(time.FixedZone("EET", 7200))),
		"numeric string": with(base("dji"), "observed_at", nil, "timestamp", "1796039940"),
	}
	for name, r := range cases {
		s, err := normalizer().Normalize(r)
		if err != nil || !s.ObservedAt.Equal(want) || s.ObservedAt.Location() != time.UTC {
			t.Errorf("%s: %v, %v", name, s.ObservedAt, err)
		}
	}
	bad := map[string]telemetry.RawRecord{
		"missing":           with(base("dji"), "observed_at", nil),
		"not a time":        with(base("dji"), "observed_at", "yesterday"),
		"negative":          with(base("dji"), "observed_at", -5.0),
		"too large":         with(base("dji"), "observed_at", 1e15),
		"boot-relative":     with(base("ardupilot"), "observed_at", nil, "time_usec", 123456),
		"far in the future": with(base("dji"), "observed_at", now.Add(10*time.Minute).Format(time.RFC3339)),
	}
	for name, r := range bad {
		if _, err := normalizer().Normalize(r); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestEventIdentity(t *testing.T) {
	a, err := normalizer().Normalize(base("dji"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := normalizer().Normalize(base("dji"))
	if len(a.EventID) != 64 || a.EventID != b.EventID {
		t.Fatalf("derived IDs %q and %q are not a stable SHA-256", a.EventID, b.EventID)
	}
	c, _ := normalizer().Normalize(with(base("dji"), "observed_at", "2026-11-30T11:59:01Z"))
	if c.EventID == a.EventID {
		t.Error("different observation times produced the same event ID")
	}
	explicit, _ := normalizer().Normalize(with(base("dji"), "event_id", "evt-7"))
	if explicit.EventID != "evt-7" {
		t.Errorf("explicit event ID = %q", explicit.EventID)
	}
	numeric, err := normalizer().Normalize(with(base("ardupilot"), "drone_sn", nil, "sysid", 1))
	if err != nil || len(numeric.EventID) != 64 {
		t.Errorf("numeric system ID: %q, %v", numeric.EventID, err)
	}
	if _, err := normalizer().Normalize(with(base("dji"), "drone_sn", nil)); err == nil {
		t.Error("record without any drone identifier accepted")
	}
}

func TestCountersAreValidated(t *testing.T) {
	for name, r := range map[string]telemetry.RawRecord{
		"missing flight time":  with(base("dji"), "flight_time_seconds", nil),
		"negative flight time": with(base("dji"), "flight_time_seconds", -1),
		"fractional cycles":    with(base("dji"), "battery_cycles", 1.5),
		"text cycles":          with(base("dji"), "battery_cycles", "many"),
		"missing cycles":       with(base("dji"), "battery_cycles", nil),
		"infinite flight time": with(base("dji"), "flight_time_seconds", math.Inf(1)),
		"not a number":         with(base("dji"), "flight_time_seconds", math.NaN()),
		"unsupported type":     with(base("dji"), "flight_time_seconds", true),
		"counter beyond int64": with(base("dji"), "flight_time_seconds", float64(math.MaxInt64)),
	} {
		if _, err := normalizer().Normalize(r); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	s, err := normalizer().Normalize(with(base("dji"), "flight_time_seconds", nil, "total_flight_time", "7200", "battery_cycles", nil, "battery_loop_times", int64(30)))
	if err != nil || s.FlightTimeSeconds != 7200 || s.BatteryCycles != 30 {
		t.Errorf("DJI counter aliases = %d, %d, %v", s.FlightTimeSeconds, s.BatteryCycles, err)
	}
}

func TestUnitConversions(t *testing.T) {
	s, err := normalizer().Normalize(with(base("csv"), "altitude_ft", 100.0, "speed_kmh", 36.0, "battery_fraction", 0.5))
	if err != nil {
		t.Fatal(err)
	}
	if !near(s.AltitudeM, 30.48) || !near(s.SpeedMPS, 10) || !near(s.BatteryPercent, 50) {
		t.Errorf("converted = %v m, %v m/s, %v %%", *s.AltitudeM, *s.SpeedMPS, *s.BatteryPercent)
	}
	s, err = normalizer().Normalize(with(base("csv"), "altitude_mm", 12000, "speed_mph", 10))
	if err != nil || !near(s.AltitudeM, 12) || !near(s.SpeedMPS, 4.4704) {
		t.Errorf("mm/mph = %v, %v, %v", s.AltitudeM, s.SpeedMPS, err)
	}
	s, err = normalizer().Normalize(with(base("csv"), "altitude_m", 5.0, "altitude_ft", 100.0))
	if err != nil || !near(s.AltitudeM, 5) {
		t.Error("a direct metre value must win over a converted one")
	}
	if _, err := normalizer().Normalize(with(base("csv"), "speed_kmh", "fast")); err == nil {
		t.Error("non-numeric converted field accepted")
	}
}

func TestMAVLinkScaledValues(t *testing.T) {
	s, err := normalizer().Normalize(with(base("ardupilot"), "lat", int32(300512345), "lon", int32(311234567), "relative_alt", 22000))
	if err != nil {
		t.Fatal(err)
	}
	if !near(s.Latitude, 30.0512345) || !near(s.Longitude, 31.1234567) || !near(s.AltitudeM, 22) {
		t.Errorf("MAVLink scaling = %v, %v, %v", *s.Latitude, *s.Longitude, *s.AltitudeM)
	}
	s, err = normalizer().Normalize(with(base("ardupilot"), "latitude_deg", 30.5, "longitude_deg", 31.5, "lat", int32(1)))
	if err != nil || !near(s.Latitude, 30.5) {
		t.Errorf("degree field must not be rescaled: %v, %v", s.Latitude, err)
	}
	if _, err := normalizer().Normalize(with(base("ardupilot"), "alt", "high")); err == nil {
		t.Error("non-numeric MAVLink altitude accepted")
	}
}

func TestHeightRequiresMSLReference(t *testing.T) {
	s, err := normalizer().Normalize(with(base("csv"), "height", 40.0))
	if err != nil || s.AltitudeM != nil {
		t.Errorf("ellipsoidal height used as altitude: %v, %v", s.AltitudeM, err)
	}
	s, err = normalizer().Normalize(with(base("csv"), "height", 40.0, "height_reference", "msl"))
	if err != nil || !near(s.AltitudeM, 40) {
		t.Errorf("MSL height = %v, %v", s.AltitudeM, err)
	}
	if _, err := normalizer().Normalize(with(base("csv"), "height", "x", "height_reference", "msl")); err == nil {
		t.Error("invalid MSL height accepted")
	}
}

func TestFaultFlagFormatsAreAcceptedAndSorted(t *testing.T) {
	cases := []struct {
		value any
		want  []string
	}{
		{[]string{"gps"}, []string{"gps"}},
		{[]any{"motor", "gps"}, []string{"gps", "motor"}},
		{"gps;motor,imu", []string{"gps", "imu", "motor"}},
		{"", []string{}},
	}
	for _, c := range cases {
		s, err := normalizer().Normalize(with(base("dji"), "fault_flags", c.value))
		if err != nil || len(s.FaultFlags) != len(c.want) {
			t.Errorf("fault_flags %#v = %v, %v", c.value, s.FaultFlags, err)
			continue
		}
		for i := range c.want {
			if s.FaultFlags[i] != c.want[i] {
				t.Errorf("fault_flags %#v = %v", c.value, s.FaultFlags)
			}
		}
	}
	for _, bad := range []any{[]any{"gps", 7}, 42} {
		if _, err := normalizer().Normalize(with(base("dji"), "fault_flags", bad)); err == nil {
			t.Errorf("fault_flags %#v accepted", bad)
		}
	}
}

func TestRangesAndStatusAreValidated(t *testing.T) {
	for name, r := range map[string]telemetry.RawRecord{
		"latitude out of range": with(base("dji"), "latitude", 91.0),
		"battery above 100":     with(base("dji"), "battery_percent", 101.0),
		"unknown status":        with(base("dji"), "status", "flying-ish"),
		"non-numeric latitude":  with(base("dji"), "latitude", "north"),
	} {
		if _, err := normalizer().Normalize(r); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	s, err := normalizer().Normalize(with(base("dji"), "status", "in_mission", "latitude", "30.1", "longitude", 31.2))
	if err != nil || s.Status != "in_mission" || !near(s.Latitude, 30.1) {
		t.Errorf("valid record = %+v, %v", s, err)
	}
	if s, _ := normalizer().Normalize(base("dji")); s.Status != "unknown" {
		t.Errorf("default status = %q, want unknown", s.Status)
	}
}

func TestProcessStage(t *testing.T) {
	n := normalizer()
	if n.Name() != "telemetry-normalizer" || New() == nil {
		t.Fatal("stage identity")
	}
	out, err := n.Process(context.Background(), base("dji"))
	if err != nil || out["source"] != "dji" || out["event_id"] == "" {
		t.Fatalf("Process = %v, %v", out, err)
	}
	if _, err := n.Process(context.Background(), base("parrot")); err == nil {
		t.Error("Process accepted an unsupported source")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := n.Process(ctx, base("dji")); err == nil {
		t.Error("Process ignored a cancelled context")
	}
}
