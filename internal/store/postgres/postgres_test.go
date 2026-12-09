package postgres

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"yunyez/internal/store"
	"yunyez/internal/trip"
)

// 集成测试需要真实 Postgres：
//
//	YUNYEZ_TEST_POSTGRES_DSN='postgres://postgres:root@127.0.0.1:5432/yunyez?sslmode=disable' go test ./internal/store/postgres/...
func openTestStore(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("YUNYEZ_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("未设置 YUNYEZ_TEST_POSTGRES_DSN，跳过 Postgres 集成测试")
	}
	ctx := context.Background()
	st, err := Open(ctx, dsn)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	return st
}

func TestPostgresRoundTrip(t *testing.T) {
	st := openTestStore(t)
	ctx := context.Background()
	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	base := time.Now().UTC().Truncate(time.Microsecond)
	later := base.Add(time.Hour)

	sid := "s-" + suffix
	trid := "trip-" + suffix
	segID := "seg-" + suffix

	// trip + segment（segment 依赖 trip）
	tr := trip.Trip{ID: trid, DeviceID: "dev-1", Status: trip.TripStatusEnded, StartedAt: base, EndedAt: &later}
	if err := st.Trips().Create(ctx, tr); err != nil {
		t.Fatalf("create trip: %v", err)
	}
	if err := st.Trips().Create(ctx, tr); !errors.Is(err, store.ErrDuplicate) {
		t.Fatalf("重复 trip 应返回 ErrDuplicate，实际 %v", err)
	}
	if _, err := st.Trips().Get(ctx, trid); err != nil {
		t.Fatalf("get trip: %v", err)
	}

	seg := trip.Segment{ID: segID, TripID: trid, Kind: trip.SegmentKindAudio, StartedAt: base}
	if err := st.Segments().Create(ctx, seg); err != nil {
		t.Fatalf("create segment: %v", err)
	}
	if err := st.Segments().Seal(ctx, segID, "storage/rec/a.pcm", later, 32000); err != nil {
		t.Fatalf("seal segment: %v", err)
	}
	segs, err := st.Segments().ListByTrip(ctx, trid)
	if err != nil {
		t.Fatalf("list segments: %v", err)
	}
	if len(segs) != 1 || segs[0].URI != "storage/rec/a.pcm" || segs[0].Bytes != 32000 {
		t.Fatalf("segment 结果不符合预期：%+v", segs)
	}

	// session + transcripts
	sess := store.SessionRecord{ID: sid, DeviceID: "dev-1", Engine: "fake", StartedAt: base}
	if err := st.Sessions().Create(ctx, sess); err != nil {
		t.Fatalf("create session: %v", err)
	}
	trs := []trip.Transcript{
		{ID: "t2-" + suffix, SessionID: sid, TurnID: "turn-1", Speaker: trip.SpeakerAssistant, Text: "第二句", Final: true, StartedAt: base.Add(2 * time.Second)},
		{ID: "t1-" + suffix, SessionID: sid, TurnID: "turn-1", Speaker: trip.SpeakerUser, Text: "第一句", Final: true, StartedAt: base.Add(time.Second)},
	}
	for _, v := range trs {
		if err := st.Transcripts().Append(ctx, v); err != nil {
			t.Fatalf("append transcript: %v", err)
		}
	}
	got, err := st.Transcripts().ListBySession(ctx, sid)
	if err != nil {
		t.Fatalf("list transcripts: %v", err)
	}
	if len(got) != 2 || got[0].Speaker != trip.SpeakerUser || got[1].Speaker != trip.SpeakerAssistant {
		t.Fatalf("转写排序或内容不符合预期：%+v", got)
	}

	// delegation
	did := "d-" + suffix
	d := store.DelegationRecord{
		ID: did, SessionID: sid, TurnID: "turn-1", Summary: "标记地点",
		Status: store.DelegationPending, CreatedAt: base,
	}
	if err := st.Delegations().Create(ctx, d); err != nil {
		t.Fatalf("create delegation: %v", err)
	}
	if err := st.Delegations().Resolve(ctx, did, store.DelegationResolved, "已标记", "", later, 1200); err != nil {
		t.Fatalf("resolve delegation: %v", err)
	}
	dg, err := st.Delegations().Get(ctx, did)
	if err != nil {
		t.Fatalf("get delegation: %v", err)
	}
	if dg.Status != store.DelegationResolved || dg.Result != "已标记" || dg.ElapsedMS != 1200 {
		t.Fatalf("委派结果不符合预期：%+v", dg)
	}

	// usage upsert
	u := store.UsageRecord{SessionID: sid, Engine: "fake", SessionSeconds: 30, BackendTokens: 300, StartedAt: base}
	if err := st.Usages().Upsert(ctx, u); err != nil {
		t.Fatalf("upsert usage: %v", err)
	}
	u.SessionSeconds = 45
	if err := st.Usages().Upsert(ctx, u); err != nil {
		t.Fatalf("upsert usage 更新: %v", err)
	}
	ug, err := st.Usages().Get(ctx, sid)
	if err != nil {
		t.Fatalf("get usage: %v", err)
	}
	if ug.SessionSeconds != 45 {
		t.Fatalf("usage 未覆盖：%+v", ug)
	}

	// 关闭 session + not found 语义
	if err := st.Sessions().Close(ctx, sid, later); err != nil {
		t.Fatalf("close session: %v", err)
	}
	if err := st.Sessions().Close(ctx, "missing-"+suffix, later); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("未命中应返回 ErrNotFound，实际 %v", err)
	}
	if _, err := st.Sessions().Get(ctx, "missing-"+suffix); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("Get 未命中应返回 ErrNotFound，实际 %v", err)
	}
}
