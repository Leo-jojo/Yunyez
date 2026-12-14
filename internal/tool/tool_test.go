package tool

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"yunyez/internal/session"
	"yunyez/internal/store/memstore"
	"yunyez/internal/trip"
)

type fakeDispatcher struct {
	call   session.DeviceCall
	result string
	err    error
}

func (f *fakeDispatcher) Call(ctx context.Context, call session.DeviceCall) (session.DeviceCallResult, error) {
	f.call = call
	if f.err != nil {
		return session.DeviceCallResult{}, f.err
	}
	return session.DeviceCallResult{OK: true, ResultJSON: f.result}, nil
}

func TestMarkMomentCallsDevice(t *testing.T) {
	d := &fakeDispatcher{result: `{"moment_id":"m-1"}`}
	out, err := MarkMoment{}.Execute(context.Background(), Env{Dispatcher: d}, json.RawMessage(`{"note":"看到海了"}`))
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if out != `{"moment_id":"m-1"}` {
		t.Errorf("结果 = %q", out)
	}
	if d.call.Name != "mark_moment" || d.call.ArgsJSON != `{"note":"看到海了"}` {
		t.Errorf("设备调用 = %+v", d.call)
	}
	if d.call.CallID == "" {
		t.Error("call_id 不应为空")
	}
}

func TestDeviceToolWithoutDispatcher(t *testing.T) {
	if _, err := (MarkMoment{}).Execute(context.Background(), Env{}, nil); err == nil {
		t.Fatal("缺少设备应报错")
	}
}

func TestTripStatus(t *testing.T) {
	ctx := context.Background()
	st := memstore.New()
	base := time.Now().Add(-time.Hour).UTC()
	end := time.Now().UTC()

	tr := trip.Trip{ID: "trip-1", DeviceID: "dev-1", Title: "环湖", Status: trip.TripStatusEnded, StartedAt: base, EndedAt: &end}
	if err := st.Trips().Create(ctx, tr); err != nil {
		t.Fatalf("create trip: %v", err)
	}
	seg := trip.Segment{ID: "seg-1", TripID: tr.ID, Kind: trip.SegmentKindAudio, StartedAt: base, EndedAt: &end, URI: "storage/x.pcm"}
	if err := st.Segments().Create(ctx, seg); err != nil {
		t.Fatalf("create segment: %v", err)
	}

	out, err := TripStatus{}.Execute(ctx, Env{Store: st, TripID: tr.ID}, nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("结果不是 JSON：%v", err)
	}
	if got["trip_id"] != "trip-1" || got["status"] != "ended" {
		t.Errorf("结果 = %v", got)
	}
	if got["segments"].(float64) != 1 {
		t.Errorf("segments = %v，want 1", got["segments"])
	}
}

func TestTripStatusRequiresTrip(t *testing.T) {
	if _, err := (TripStatus{}).Execute(context.Background(), Env{Store: memstore.New()}, nil); err == nil {
		t.Fatal("缺少行程应报错")
	}
}

func TestRegistrySpecsSorted(t *testing.T) {
	r := NewRegistry(MarkMoment{}, StopCapture{}, TripStatus{})
	specs := r.Specs()
	if len(specs) != 3 {
		t.Fatalf("specs = %d，want 3", len(specs))
	}
	if specs[0].Name != "get_trip_status" || specs[1].Name != "mark_moment" || specs[2].Name != "stop_capture" {
		t.Errorf("排序不符合预期：%v", []string{specs[0].Name, specs[1].Name, specs[2].Name})
	}
	if _, ok := r.Get("mark_moment"); !ok {
		t.Error("Get(mark_moment) 应命中")
	}
	if _, ok := r.Get("nope"); ok {
		t.Error("未知工具不应命中")
	}
}
