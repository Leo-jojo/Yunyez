package trip

import (
	"testing"
	"time"
)

var (
	base    = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	anHour  = base.Add(time.Hour)
	ptrHour = &anHour
)

func mustValidTrip() Trip {
	return Trip{
		ID:        "trip-1",
		DeviceID:  "dev-1",
		Status:    TripStatusEnded,
		StartedAt: base,
		EndedAt:   ptrHour,
	}
}

func TestTripValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Trip)
		wantErr bool
	}{
		{"valid active", func(tr *Trip) { tr.Status = TripStatusActive; tr.EndedAt = nil }, false},
		{"valid ended", func(tr *Trip) {}, false},
		{"empty id", func(tr *Trip) { tr.ID = "" }, true},
		{"empty device", func(tr *Trip) { tr.DeviceID = "" }, true},
		{"zero start", func(tr *Trip) { tr.StartedAt = time.Time{} }, true},
		{"active with ended_at", func(tr *Trip) { tr.Status = TripStatusActive }, true},
		{"ended without ended_at", func(tr *Trip) { tr.EndedAt = nil }, true},
		{"ended before start", func(tr *Trip) { early := base.Add(-time.Minute); tr.EndedAt = &early }, true},
		{"unknown status", func(tr *Trip) { tr.Status = "paused" }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := mustValidTrip()
			tt.mutate(&tr)
			if err := tr.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestTripDuration(t *testing.T) {
	tr := mustValidTrip()
	if got := tr.Duration(anHour.Add(time.Hour)); got != time.Hour {
		t.Errorf("已结束旅行时长 = %v, want 1h", got)
	}

	active := mustValidTrip()
	active.Status = TripStatusActive
	active.EndedAt = nil
	if got := active.Duration(base.Add(30 * time.Minute)); got != 30*time.Minute {
		t.Errorf("进行中旅行时长 = %v, want 30m", got)
	}
	if got := active.Duration(base.Add(-time.Minute)); got != 0 {
		t.Errorf("时钟回拨应返回 0，实际 %v", got)
	}
}

func TestTripContains(t *testing.T) {
	tr := mustValidTrip()
	now := anHour.Add(time.Hour)
	cases := []struct {
		at   time.Time
		want bool
	}{
		{base.Add(-time.Second), false},
		{base, true},
		{base.Add(30 * time.Minute), true},
		{anHour, true},
		{anHour.Add(time.Second), false},
	}
	for _, c := range cases {
		if got := tr.Contains(c.at, now); got != c.want {
			t.Errorf("Contains(%s) = %v, want %v", c.at, got, c.want)
		}
	}

	active := mustValidTrip()
	active.Status = TripStatusActive
	active.EndedAt = nil
	if !active.Contains(now.Add(-time.Minute), now) {
		t.Error("进行中的旅行应包含 now 之前的时刻")
	}
	if active.Contains(now.Add(time.Minute), now) {
		t.Error("进行中的旅行不应包含 now 之后的时刻")
	}
}

func TestTrackValidate(t *testing.T) {
	validPoint := Point{Location: Location{Lat: 30.1, Lon: 120.2}, AccuracyM: 5, At: base}

	tests := []struct {
		name    string
		track   Track
		wantErr bool
	}{
		{"empty points allowed", Track{TripID: "trip-1"}, false},
		{"valid", Track{TripID: "trip-1", Points: []Point{validPoint, {Location: Location{Lat: 30.2, Lon: 120.3}, At: anHour}}}, false},
		{"missing trip id", Track{}, true},
		{"bad lat", Track{TripID: "trip-1", Points: []Point{{Location: Location{Lat: 91, Lon: 0}, At: base}}}, true},
		{"bad lon", Track{TripID: "trip-1", Points: []Point{{Location: Location{Lat: 0, Lon: 181}, At: base}}}, true},
		{"negative accuracy", Track{TripID: "trip-1", Points: []Point{{Location: Location{Lat: 0, Lon: 0}, AccuracyM: -1, At: base}}}, true},
		{"zero time", Track{TripID: "trip-1", Points: []Point{{Location: Location{Lat: 0, Lon: 0}}}}, true},
		{"not monotonic", Track{TripID: "trip-1", Points: []Point{
			{Location: Location{Lat: 0, Lon: 0}, At: anHour},
			{Location: Location{Lat: 0, Lon: 0}, At: base},
		}}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.track.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestTrackSort(t *testing.T) {
	tr := Track{TripID: "trip-1", Points: []Point{
		{Location: Location{Lat: 30.2, Lon: 0}, At: anHour},
		{Location: Location{Lat: 30.1, Lon: 0}, At: base},
	}}
	tr.Sort()
	if err := tr.Validate(); err != nil {
		t.Fatalf("排序后应合法：%v", err)
	}
	if tr.Points[0].At != base {
		t.Error("排序后第一个点应是最早的点")
	}
}

func TestSegmentValidate(t *testing.T) {
	valid := Segment{ID: "seg-1", TripID: "trip-1", Kind: SegmentKindAudio, StartedAt: base}

	tests := []struct {
		name    string
		mutate  func(*Segment)
		wantErr bool
	}{
		{"open segment", func(s *Segment) {}, false},
		{"sealed with uri", func(s *Segment) { s.EndedAt = ptrHour; s.URI = "s3://x" }, false},
		{"sealed without uri", func(s *Segment) { s.EndedAt = ptrHour }, true},
		{"empty id", func(s *Segment) { s.ID = "" }, true},
		{"empty trip id", func(s *Segment) { s.TripID = "" }, true},
		{"bad kind", func(s *Segment) { s.Kind = "gif" }, true},
		{"zero start", func(s *Segment) { s.StartedAt = time.Time{} }, true},
		{"end before start", func(s *Segment) { early := base.Add(-time.Minute); s.EndedAt = &early; s.URI = "x" }, true},
		{"negative bytes", func(s *Segment) { s.Bytes = -1 }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := valid
			tt.mutate(&s)
			if err := s.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestSegmentValidateInTrip(t *testing.T) {
	tr := mustValidTrip()
	now := anHour.Add(time.Hour)

	ok := Segment{ID: "seg-1", TripID: tr.ID, Kind: SegmentKindAudio, StartedAt: base.Add(time.Minute)}
	if err := ok.ValidateInTrip(tr, now); err != nil {
		t.Fatalf("范围内片段应合法：%v", err)
	}

	wrongTrip := ok
	wrongTrip.TripID = "trip-2"
	if err := wrongTrip.ValidateInTrip(tr, now); err == nil {
		t.Fatal("trip_id 不一致应报错")
	}

	outside := ok
	outside.StartedAt = anHour.Add(time.Hour)
	if err := outside.ValidateInTrip(tr, now); err == nil {
		t.Fatal("超出旅行范围应报错")
	}
}

func TestTranscriptValidate(t *testing.T) {
	valid := Transcript{
		ID: "tr-1", SessionID: "s-1", TurnID: "turn-1",
		Speaker: SpeakerUser, Text: "你好", Final: true, StartedAt: base,
	}

	tests := []struct {
		name    string
		mutate  func(*Transcript)
		wantErr bool
	}{
		{"valid final", func(t *Transcript) {}, false},
		{"partial empty text", func(t *Transcript) { t.Text = ""; t.Final = false }, false},
		{"final empty text", func(t *Transcript) { t.Text = "" }, true},
		{"empty id", func(t *Transcript) { t.ID = "" }, true},
		{"empty session", func(t *Transcript) { t.SessionID = "" }, true},
		{"empty turn", func(t *Transcript) { t.TurnID = "" }, true},
		{"bad speaker", func(t *Transcript) { t.Speaker = "robot" }, true},
		{"zero start", func(t *Transcript) { t.StartedAt = time.Time{} }, true},
		{"end before start", func(t *Transcript) { early := base.Add(-time.Minute); t.EndedAt = &early }, true},
		{"negative audio", func(t *Transcript) { t.AudioMS = -1 }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr := valid
			tt.mutate(&tr)
			if err := tr.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestMomentValidateInTrip(t *testing.T) {
	tr := mustValidTrip()
	now := anHour.Add(time.Hour)
	m := Moment{ID: "m-1", TripID: tr.ID, Note: "看到海了", At: base.Add(10 * time.Minute)}

	if err := m.ValidateInTrip(tr, now); err != nil {
		t.Fatalf("范围内时刻应合法：%v", err)
	}

	m.TripID = "trip-2"
	if err := m.ValidateInTrip(tr, now); err == nil {
		t.Fatal("trip_id 不一致应报错")
	}

	m.TripID = tr.ID
	m.At = anHour.Add(time.Hour)
	if err := m.ValidateInTrip(tr, now); err == nil {
		t.Fatal("超出旅行范围应报错")
	}
}

func TestPlaceValidate(t *testing.T) {
	valid := Place{ID: "p-1", Name: "西湖", Lat: 30.25, Lon: 120.15, RadiusM: 200}

	tests := []struct {
		name    string
		mutate  func(*Place)
		wantErr bool
	}{
		{"valid", func(p *Place) {}, false},
		{"empty id", func(p *Place) { p.ID = "" }, true},
		{"empty name", func(p *Place) { p.Name = "" }, true},
		{"bad lat", func(p *Place) { p.Lat = -91 }, true},
		{"bad lon", func(p *Place) { p.Lon = 181 }, true},
		{"zero radius", func(p *Place) { p.RadiusM = 0 }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := valid
			tt.mutate(&p)
			if err := p.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("Validate() err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}
