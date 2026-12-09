// Package trip 是旅行记录的领域模型。
//
// 设计约束：
//   - 只依赖标准库，不 import 任何 IO / 框架包，可被任意层引用；
//   - 只包含类型与不变量校验，不做持久化、不生成 ID、不读时钟；
//   - 跨对象一致性（例如 Moment 必须落在 Trip 时间范围内）用显式的 ValidateIn 方法表达，
//     不引入全局校验器。
package trip

import (
	"fmt"
	"sort"
	"time"
)

// TripStatus 表示一次旅行的状态。
type TripStatus string

const (
	TripStatusActive TripStatus = "active"
	TripStatusEnded  TripStatus = "ended"
)

// SessionMode 这里不定义；对话与会话属于 session 包，trip 只认记录。

// Trip 是一次旅行，是所有记录对象的根。
type Trip struct {
	ID        string
	DeviceID  string
	Title     string
	Status    TripStatus
	StartedAt time.Time
	EndedAt   *time.Time
}

// Validate 校验 Trip 自身的一致性。
func (t Trip) Validate() error {
	if t.ID == "" {
		return fmt.Errorf("trip.id 不能为空")
	}
	if t.DeviceID == "" {
		return fmt.Errorf("trip.device_id 不能为空")
	}
	if t.StartedAt.IsZero() {
		return fmt.Errorf("trip.started_at 不能为零值")
	}
	switch t.Status {
	case TripStatusActive:
		if t.EndedAt != nil {
			return fmt.Errorf("trip.status=active 时 ended_at 必须为空")
		}
	case TripStatusEnded:
		if t.EndedAt == nil {
			return fmt.Errorf("trip.status=ended 时 ended_at 必填")
		}
		if t.EndedAt.Before(t.StartedAt) {
			return fmt.Errorf("trip.ended_at(%s) 早于 started_at(%s)", t.EndedAt, t.StartedAt)
		}
	default:
		return fmt.Errorf("trip.status 非法：%q", t.Status)
	}
	return nil
}

// Duration 返回旅行时长：已结束取起止差，进行中取 now 与起点的差。
// 时钟回拨导致负值时返回 0。
func (t Trip) Duration(now time.Time) time.Duration {
	end := now
	if t.EndedAt != nil {
		end = *t.EndedAt
	}
	d := end.Sub(t.StartedAt)
	if d < 0 {
		return 0
	}
	return d
}

// Contains 判断某个时刻是否落在旅行时间范围内（进行中的旅行以 now 为上界）。
func (t Trip) Contains(at, now time.Time) bool {
	if at.Before(t.StartedAt) {
		return false
	}
	if t.EndedAt != nil {
		return !at.After(*t.EndedAt)
	}
	return !at.After(now)
}

// Location 是可选的地理位置。
type Location struct {
	Lat float64
	Lon float64
}

// Validate 校验经纬度范围。
func (l Location) Validate() error {
	if l.Lat < -90 || l.Lat > 90 {
		return fmt.Errorf("location.lat 越界：%v", l.Lat)
	}
	if l.Lon < -180 || l.Lon > 180 {
		return fmt.Errorf("location.lon 越界：%v", l.Lon)
	}
	return nil
}

// Point 是轨迹上的一个采样点。
type Point struct {
	Location
	AltM      float64
	AccuracyM float64
	At        time.Time
}

// Validate 校验单个轨迹点。
func (p Point) Validate() error {
	if err := p.Location.Validate(); err != nil {
		return err
	}
	if p.AccuracyM < 0 {
		return fmt.Errorf("point.accuracy_m 不能为负：%v", p.AccuracyM)
	}
	if p.At.IsZero() {
		return fmt.Errorf("point.at 不能为零值")
	}
	return nil
}

// Track 是一次旅行的轨迹。
type Track struct {
	TripID string
	Points []Point
}

// Sort 按时间稳定排序（用于接收乱序采样）。
func (t *Track) Sort() {
	sort.SliceStable(t.Points, func(i, j int) bool {
		return t.Points[i].At.Before(t.Points[j].At)
	})
}

// Validate 校验轨迹：TripID 必填、每个点合法、时间单调不减。
func (t Track) Validate() error {
	if t.TripID == "" {
		return fmt.Errorf("track.trip_id 不能为空")
	}
	for i, p := range t.Points {
		if err := p.Validate(); err != nil {
			return fmt.Errorf("track.points[%d]: %w", i, err)
		}
		if i > 0 && p.At.Before(t.Points[i-1].At) {
			return fmt.Errorf("track.points[%d].at(%s) 早于前一点(%s)", i, p.At, t.Points[i-1].At)
		}
	}
	return nil
}

// SegmentKind 是媒体片段的类型。
type SegmentKind string

const (
	SegmentKindAudio SegmentKind = "audio"
	SegmentKindVideo SegmentKind = "video"
	SegmentKindPhoto SegmentKind = "photo"
)

// Segment 是一段媒体（音频/视频/照片），是旅行记录的最小可回放单元。
type Segment struct {
	ID        string
	TripID    string
	Kind      SegmentKind
	URI       string // 落盘或对象存储路径；片段封口前可为空
	StartedAt time.Time
	EndedAt   *time.Time
	Bytes     int64
}

// Validate 校验片段自身的一致性。
func (s Segment) Validate() error {
	if s.ID == "" {
		return fmt.Errorf("segment.id 不能为空")
	}
	if s.TripID == "" {
		return fmt.Errorf("segment.trip_id 不能为空")
	}
	switch s.Kind {
	case SegmentKindAudio, SegmentKindVideo, SegmentKindPhoto:
	default:
		return fmt.Errorf("segment.kind 非法：%q", s.Kind)
	}
	if s.StartedAt.IsZero() {
		return fmt.Errorf("segment.started_at 不能为零值")
	}
	if s.EndedAt != nil {
		if s.EndedAt.Before(s.StartedAt) {
			return fmt.Errorf("segment.ended_at 早于 started_at")
		}
		if s.URI == "" {
			return fmt.Errorf("segment 已封口（ended_at 非空）但 uri 为空")
		}
	}
	if s.Bytes < 0 {
		return fmt.Errorf("segment.bytes 不能为负：%d", s.Bytes)
	}
	return nil
}

// Duration 返回片段时长；未封口时取 now 与起点差。
func (s Segment) Duration(now time.Time) time.Duration {
	end := now
	if s.EndedAt != nil {
		end = *s.EndedAt
	}
	d := end.Sub(s.StartedAt)
	if d < 0 {
		return 0
	}
	return d
}

// ValidateInTrip 校验片段落在旅行时间范围内。
func (s Segment) ValidateInTrip(t Trip, now time.Time) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.TripID != t.ID {
		return fmt.Errorf("segment.trip_id(%q) 与 trip.id(%q) 不一致", s.TripID, t.ID)
	}
	if !t.Contains(s.StartedAt, now) {
		return fmt.Errorf("segment.started_at 不在旅行时间范围内")
	}
	if s.EndedAt != nil && !t.Contains(*s.EndedAt, now) {
		return fmt.Errorf("segment.ended_at 不在旅行时间范围内")
	}
	return nil
}

// Speaker 是转写的说话方。
type Speaker string

const (
	SpeakerUser      Speaker = "user"
	SpeakerAssistant Speaker = "assistant"
)

// Transcript 是一段转写，属于某个会话的某个 turn。
//
// 它是旅行日志的产品资产：即使音频丢失，文本也要能支撑检索与回放。
type Transcript struct {
	ID        string
	SessionID string
	TurnID    string
	SegmentID string // 可选：对应音频片段
	Speaker   Speaker
	Text      string
	Final     bool
	StartedAt time.Time
	EndedAt   *time.Time
	AudioMS   int64
}

// Validate 校验转写。
func (t Transcript) Validate() error {
	if t.ID == "" {
		return fmt.Errorf("transcript.id 不能为空")
	}
	if t.SessionID == "" {
		return fmt.Errorf("transcript.session_id 不能为空")
	}
	if t.TurnID == "" {
		return fmt.Errorf("transcript.turn_id 不能为空")
	}
	switch t.Speaker {
	case SpeakerUser, SpeakerAssistant:
	default:
		return fmt.Errorf("transcript.speaker 非法：%q", t.Speaker)
	}
	if t.Final && t.Text == "" {
		return fmt.Errorf("transcript 定稿时 text 不能为空")
	}
	if t.StartedAt.IsZero() {
		return fmt.Errorf("transcript.started_at 不能为零值")
	}
	if t.EndedAt != nil && t.EndedAt.Before(t.StartedAt) {
		return fmt.Errorf("transcript.ended_at 早于 started_at")
	}
	if t.AudioMS < 0 {
		return fmt.Errorf("transcript.audio_ms 不能为负：%d", t.AudioMS)
	}
	return nil
}

// Moment 是用户主动标记的一个时刻（"标记这里"）。
type Moment struct {
	ID        string
	TripID    string
	Note      string
	At        time.Time
	Location  *Location
	SegmentID string
}

// Validate 校验 Moment 自身（不校验所属旅行）。
func (m Moment) Validate() error {
	if m.ID == "" {
		return fmt.Errorf("moment.id 不能为空")
	}
	if m.TripID == "" {
		return fmt.Errorf("moment.trip_id 不能为空")
	}
	if m.At.IsZero() {
		return fmt.Errorf("moment.at 不能为零值")
	}
	if m.Location != nil {
		if err := m.Location.Validate(); err != nil {
			return err
		}
	}
	return nil
}

// ValidateInTrip 校验 Moment 落在旅行时间范围内。
func (m Moment) ValidateInTrip(t Trip, now time.Time) error {
	if err := m.Validate(); err != nil {
		return err
	}
	if m.TripID != t.ID {
		return fmt.Errorf("moment.trip_id(%q) 与 trip.id(%q) 不一致", m.TripID, t.ID)
	}
	if !t.Contains(m.At, now) {
		return fmt.Errorf("moment.at 不在旅行时间范围内")
	}
	return nil
}

// Place 是一个地点（用户命名或从地图选择）。
type Place struct {
	ID      string
	Name    string
	Lat     float64
	Lon     float64
	RadiusM float64
	Source  string // 可选：user / map / poi
}

// Validate 校验地点。
func (p Place) Validate() error {
	if p.ID == "" {
		return fmt.Errorf("place.id 不能为空")
	}
	if p.Name == "" {
		return fmt.Errorf("place.name 不能为空")
	}
	if err := (Location{Lat: p.Lat, Lon: p.Lon}).Validate(); err != nil {
		return err
	}
	if p.RadiusM <= 0 {
		return fmt.Errorf("place.radius_m 必须大于 0")
	}
	return nil
}
