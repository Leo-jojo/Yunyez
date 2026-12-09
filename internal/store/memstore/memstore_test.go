package memstore

import (
	"context"
	"errors"
	"testing"
	"time"

	"yunyez/internal/store"
	"yunyez/internal/trip"
)

var (
	base   = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	anHour = base.Add(time.Hour)
)

func newSession() store.SessionRecord {
	return store.SessionRecord{ID: "s-1", DeviceID: "dev-1", Engine: "fake", StartedAt: base}
}

func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	st := New()
	repo := st.Sessions()

	if err := repo.Create(ctx, newSession()); err != nil {
		t.Fatalf("Create: %v", err)
	}
	got, err := repo.Get(ctx, "s-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.DeviceID != "dev-1" || got.EndedAt != nil {
		t.Fatalf("Get 结果不符合预期：%+v", got)
	}

	if err := repo.Create(ctx, newSession()); !errors.Is(err, store.ErrDuplicate) {
		t.Fatalf("重复创建应返回 ErrDuplicate，实际 %v", err)
	}

	if err := repo.Close(ctx, "s-1", anHour); err != nil {
		t.Fatalf("Close: %v", err)
	}
	got, _ = repo.Get(ctx, "s-1")
	if got.EndedAt == nil || !got.EndedAt.Equal(anHour) {
		t.Fatalf("Close 后 ended_at 不符合预期：%+v", got.EndedAt)
	}

	if err := repo.Close(ctx, "missing", anHour); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Close 未命中应返回 ErrNotFound，实际 %v", err)
	}
	if _, err := repo.Get(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get 未命中应返回 ErrNotFound，实际 %v", err)
	}
	if err := repo.Create(ctx, store.SessionRecord{}); err == nil {
		t.Fatal("非法记录应报错")
	}
}

func TestSessionCopySemantics(t *testing.T) {
	ctx := context.Background()
	st := New()
	repo := st.Sessions()
	_ = repo.Create(ctx, newSession())
	_ = repo.Close(ctx, "s-1", anHour)

	got, _ := repo.Get(ctx, "s-1")
	mutated := got.EndedAt.Add(time.Hour)
	got.EndedAt = &mutated

	again, _ := repo.Get(ctx, "s-1")
	if !again.EndedAt.Equal(anHour) {
		t.Fatal("返回值应深拷贝，修改不得影响存储")
	}
}

func TestTranscripts(t *testing.T) {
	ctx := context.Background()
	repo := New().Transcripts()

	items := []trip.Transcript{
		{ID: "t-2", SessionID: "s-1", TurnID: "turn-1", Speaker: trip.SpeakerAssistant, Text: "第二句", Final: true, StartedAt: base.Add(2 * time.Second)},
		{ID: "t-1", SessionID: "s-1", TurnID: "turn-1", Speaker: trip.SpeakerUser, Text: "第一句", Final: true, StartedAt: base.Add(time.Second)},
		{ID: "t-3", SessionID: "s-2", TurnID: "turn-9", Speaker: trip.SpeakerUser, Text: "别的会话", Final: true, StartedAt: base},
	}
	for _, it := range items {
		if err := repo.Append(ctx, it); err != nil {
			t.Fatalf("Append %s: %v", it.ID, err)
		}
	}

	if err := repo.Append(ctx, items[0]); !errors.Is(err, store.ErrDuplicate) {
		t.Fatalf("重复转写应返回 ErrDuplicate，实际 %v", err)
	}
	if err := repo.Append(ctx, trip.Transcript{ID: "bad", SessionID: "s", TurnID: "t", Speaker: trip.SpeakerUser, Final: true, StartedAt: base}); err == nil {
		t.Fatal("定稿空文本应报错")
	}

	list, err := repo.ListBySession(ctx, "s-1")
	if err != nil {
		t.Fatalf("ListBySession: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("应有 2 条，实际 %d", len(list))
	}
	if list[0].ID != "t-1" || list[1].ID != "t-2" {
		t.Fatalf("应按 started_at 排序，实际 %s, %s", list[0].ID, list[1].ID)
	}

	list[0].Text = "被篡改"
	again, _ := repo.ListBySession(ctx, "s-1")
	if again[0].Text == "被篡改" {
		t.Fatal("List 应返回深拷贝")
	}
}

func TestDelegations(t *testing.T) {
	ctx := context.Background()
	repo := New().Delegations()

	d := store.DelegationRecord{
		ID: "d-1", SessionID: "s-1", TurnID: "turn-1",
		Summary: "标记地点", Context: "用户说标记这里",
		Status: store.DelegationPending, CreatedAt: base,
	}
	if err := repo.Create(ctx, d); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := repo.Create(ctx, d); !errors.Is(err, store.ErrDuplicate) {
		t.Fatalf("重复委派应返回 ErrDuplicate，实际 %v", err)
	}

	if err := repo.Resolve(ctx, "d-1", store.DelegationResolved, "已标记", "", anHour, 1200); err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	got, _ := repo.Get(ctx, "d-1")
	if got.Status != store.DelegationResolved || got.Result != "已标记" || got.ElapsedMS != 1200 {
		t.Fatalf("Resolve 结果不符合预期：%+v", got)
	}
	if got.ResolvedAt == nil || !got.ResolvedAt.Equal(anHour) {
		t.Fatalf("resolved_at 不符合预期：%+v", got.ResolvedAt)
	}

	if err := repo.Resolve(ctx, "missing", store.DelegationResolved, "", "", anHour, 0); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("未命中应返回 ErrNotFound，实际 %v", err)
	}
	if err := repo.Resolve(ctx, "d-1", store.DelegationPending, "", "", anHour, 0); !errors.Is(err, store.ErrInvalid) {
		t.Fatalf("非法状态应返回 ErrInvalid，实际 %v", err)
	}

	list, _ := repo.ListBySession(ctx, "s-1")
	if len(list) != 1 {
		t.Fatalf("应有 1 条委派，实际 %d", len(list))
	}
}

func TestUsageUpsert(t *testing.T) {
	ctx := context.Background()
	repo := New().Usages()

	u := store.UsageRecord{SessionID: "s-1", Engine: "fake", SessionSeconds: 10, BackendTokens: 100, StartedAt: base}
	if err := repo.Upsert(ctx, u); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	u.SessionSeconds = 20
	u.BackendTokens = 200
	if err := repo.Upsert(ctx, u); err != nil {
		t.Fatalf("Upsert 更新: %v", err)
	}
	got, err := repo.Get(ctx, "s-1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.SessionSeconds != 20 || got.BackendTokens != 200 {
		t.Fatalf("Upsert 未覆盖：%+v", got)
	}
	if _, err := repo.Get(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("未命中应返回 ErrNotFound，实际 %v", err)
	}
	if err := repo.Upsert(ctx, store.UsageRecord{SessionID: "s", Engine: "e", SessionSeconds: -1, StartedAt: base}); err == nil {
		t.Fatal("负数用量应报错")
	}
}

func TestTripsAndSegments(t *testing.T) {
	ctx := context.Background()
	st := New()

	tr := trip.Trip{ID: "trip-1", DeviceID: "dev-1", Status: trip.TripStatusEnded, StartedAt: base, EndedAt: &anHour}
	if err := st.Trips().Create(ctx, tr); err != nil {
		t.Fatalf("Create trip: %v", err)
	}
	if err := st.Trips().Create(ctx, tr); !errors.Is(err, store.ErrDuplicate) {
		t.Fatalf("重复 trip 应返回 ErrDuplicate，实际 %v", err)
	}
	if _, err := st.Trips().Get(ctx, "trip-1"); err != nil {
		t.Fatalf("Get trip: %v", err)
	}

	seg := trip.Segment{ID: "seg-1", TripID: "trip-1", Kind: trip.SegmentKindAudio, StartedAt: base}
	if err := st.Segments().Create(ctx, seg); err != nil {
		t.Fatalf("Create segment: %v", err)
	}
	if err := st.Segments().Seal(ctx, "seg-1", "storage/rec/a.pcm", anHour, 32000); err != nil {
		t.Fatalf("Seal: %v", err)
	}
	list, _ := st.Segments().ListByTrip(ctx, "trip-1")
	if len(list) != 1 || list[0].URI != "storage/rec/a.pcm" || list[0].Bytes != 32000 {
		t.Fatalf("Seal 结果不符合预期：%+v", list)
	}
	if err := st.Segments().Seal(ctx, "missing", "x", anHour, 1); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Seal 未命中应返回 ErrNotFound，实际 %v", err)
	}
}

func TestTripEnd(t *testing.T) {
	ctx := context.Background()
	st := New()

	tr := trip.Trip{ID: "trip-active", DeviceID: "dev-1", Status: trip.TripStatusActive, StartedAt: base}
	if err := st.Trips().Create(ctx, tr); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if err := st.Trips().End(ctx, tr.ID, anHour); err != nil {
		t.Fatalf("End: %v", err)
	}
	got, err := st.Trips().Get(ctx, tr.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != trip.TripStatusEnded || got.EndedAt == nil || !got.EndedAt.Equal(anHour) {
		t.Fatalf("结束状态不符合预期：%+v", got)
	}
	if err := st.Trips().End(ctx, "missing", anHour); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("未命中应返回 ErrNotFound，实际 %v", err)
	}
}

func TestSettingsRepo(t *testing.T) {
	ctx := context.Background()
	repo := New().Settings()

	if _, err := repo.MaxVersion(ctx); err != nil {
		t.Fatalf("MaxVersion: %v", err)
	}
	v1, err := repo.Put(ctx, "live", []byte("cipher-1"))
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	v2, err := repo.Put(ctx, "live", []byte("cipher-2"))
	if err != nil {
		t.Fatalf("Put 2: %v", err)
	}
	if v2 <= v1 {
		t.Fatalf("版本应递增：%d → %d", v1, v2)
	}

	got, err := repo.Get(ctx, "live")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if string(got.ValueEnc) != "cipher-2" || got.Version != v2 {
		t.Fatalf("Get = %+v", got)
	}

	if _, err := repo.Put(ctx, "", []byte("x")); err == nil {
		t.Fatal("空 section 应报错")
	}
	if _, err := repo.Put(ctx, "live", nil); err == nil {
		t.Fatal("空密文应报错")
	}
	if _, err := repo.Get(ctx, "missing"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("未命中应返回 ErrNotFound，实际 %v", err)
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List = %d，want 1", len(list))
	}

	if mv, _ := repo.MaxVersion(ctx); mv != v2 {
		t.Fatalf("MaxVersion = %d，want %d", mv, v2)
	}
}
