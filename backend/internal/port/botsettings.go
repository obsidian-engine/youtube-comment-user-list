package port

import (
	"context"
	"time"
)

// BotSettings は定期投稿 bot のオンオフの記録を表す。配信をまたいで 1 つだけ存在する。
// VideoID と EnabledAt はオンにした時点の配信と時刻で、投稿する回の判定に使う。
type BotSettings struct {
	Enabled   bool      `json:"enabled"`
	VideoID   string    `json:"videoId"`
	EnabledAt time.Time `json:"enabledAt"`

	// Messages と IntervalMinutes は画面から保存した定期投稿の文言と間隔で、ConfigSavedAt はそれを保存した時刻。
	// 保存していないときは空と 0 で、その場合は既定の文言と間隔を使う。オンオフとは独立に更新する。
	Messages        []string  `json:"messages,omitempty"`
	IntervalMinutes int       `json:"intervalMinutes,omitempty"`
	ConfigSavedAt   time.Time `json:"configSavedAt,omitempty"`

	// Templates は名前を付けて登録した文言と間隔のセット (例: 麻雀配信用)。呼び出すと画面の入力欄へ読み込む。
	// nil は一度も登録も削除もしていない状態で、初期のテンプレートを使う。全部削除した状態は空の一覧で保存し、
	// 初期のテンプレートを再び表示しないよう、omitempty を指定しない。
	Templates []BotTemplate `json:"templates"`

	// Phrases は 1 件ずつ登録した定期投稿の一言。PhrasesMigrated は古い項目 (Messages・Templates) を一言へ移した後かを表す。
	// 一言を全部削除した記録と移行の前の記録を区別するため、一言の件数でなく PhrasesMigrated で判定する。
	Phrases         []BotPhrase `json:"phrases,omitempty"`
	PhrasesMigrated bool        `json:"phrasesMigrated,omitempty"`

	// OnceVideoID は今回の一言を紐付けた配信の動画 ID。今回の一言は全部同じ配信に紐付くので、記録には 1 つだけ保存する。
	// 空は紐付けていない状態。
	OnceVideoID string `json:"onceVideoId,omitempty"`
}

// PhraseUsage は一言の使い方。保存した記録を読んで意味が分かるように文字列で保存する。
type PhraseUsage string

const (
	PhraseUsageOff    PhraseUsage = "off"    // 使わない
	PhraseUsageOnce   PhraseUsage = "once"   // 今回の配信だけ使う
	PhraseUsageAlways PhraseUsage = "always" // 毎回使う
)

// BotPhrase は 1 件ずつ登録した定期投稿の一言。ChangedAt は使い方か間隔を変えた時刻で、文の変更と、今回の一言の自動の解除では変えない。
type BotPhrase struct {
	ID              string      `json:"id"`
	Text            string      `json:"text"`
	IntervalMinutes int         `json:"intervalMinutes"`
	Usage           PhraseUsage `json:"usage"`
	ChangedAt       time.Time   `json:"changedAt"`
}

// BotTemplate は名前を付けて登録した定期投稿の文言と間隔。
type BotTemplate struct {
	Name            string   `json:"name"`
	Messages        []string `json:"messages"`
	IntervalMinutes int      `json:"intervalMinutes"`
}

// Off はオンオフの項目だけを削除した設定を返す。保存した文言と間隔は残す。
func (s BotSettings) Off() BotSettings {
	s.Enabled = false
	s.VideoID = ""
	s.EnabledAt = time.Time{}
	return s
}

// BotSettingsStore はオンオフの記録の読み書きを抽象化する。
// Load が返す version を Save に渡し、その後に別の保存があれば ErrConflict を返す。
// 記録が無いときは、オフの設定と version 0 を返す。
type BotSettingsStore interface {
	Load(ctx context.Context) (BotSettings, int64, error)
	Save(ctx context.Context, s BotSettings, version int64) error
}
