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
