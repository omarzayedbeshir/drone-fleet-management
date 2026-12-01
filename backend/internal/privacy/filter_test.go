package privacy

import (
	"context"
	"reflect"
	"testing"

	"github.com/omarzayedbeshir/drone-fleet-management/backend/internal/telemetry"
)

func TestFilterDropsMediaPayloadAndUnknownFields(t *testing.T) {
	in := telemetry.RawRecord{
		"source":         "dji",
		"device_sn":      "SN-1",
		"latitude":       30.1,
		"battery":        80,
		"camera_image":   "base64-jpeg",
		"video_url":      "rtsp://camera",
		"payload":        map[string]any{"gimbal": "data"},
		"operator_name":  "private person",
		"status":         map[string]any{"nested": "object"},
		"flight_time_s":  int64(100),
		"battery_cycles": int32(4),
		"simulated":      true,
	}
	out, err := NewFilter().Process(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	want := telemetry.RawRecord{"source": "dji", "device_sn": "SN-1", "latitude": 30.1, "battery": 80, "flight_time_s": int64(100), "battery_cycles": int32(4)}
	if !reflect.DeepEqual(out, want) {
		t.Fatalf("filtered = %#v\nwant %#v", out, want)
	}
}

func TestFilterKeepsOnlyScalarFaultCodes(t *testing.T) {
	list := []string{"gps"}
	in := telemetry.RawRecord{
		"fault_flags": list,
		"fault_codes": []any{"motor", "imu"},
		"faults":      []any{"ok", map[string]any{"image": "x"}},
		"errors":      "low_battery;gps",
	}
	out, err := NewFilter().Process(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(out["fault_flags"], []string{"gps"}) || !reflect.DeepEqual(out["fault_codes"], []any{"motor", "imu"}) || out["errors"] != "low_battery;gps" {
		t.Fatalf("fault codes = %#v", out)
	}
	if _, ok := out["faults"]; ok {
		t.Error("a fault list containing an object was kept")
	}
	list[0] = "changed"
	if out["fault_flags"].([]string)[0] != "gps" {
		t.Error("filtered output shares memory with the raw record")
	}
}

func TestFilterNilCancelledAndName(t *testing.T) {
	f := NewFilter()
	if f.Name() != "privacy-filter" {
		t.Errorf("Name = %q", f.Name())
	}
	if out, err := f.Process(context.Background(), nil); out != nil || err != nil {
		t.Errorf("nil record = %v, %v", out, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.Process(ctx, telemetry.RawRecord{"source": "dji"}); err == nil {
		t.Error("cancelled context ignored")
	}
}
