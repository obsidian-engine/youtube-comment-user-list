package usecase

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/domain"
	"github.com/obsidian-engine/youtube-comment-user-list/backend/internal/port"
)

// 登録できる一言の件数、同時に使える一言の件数、新しい一言の間隔。
const (
	MaxBotPhrases                = 30
	MaxActiveBotPhrases          = 3
	DefaultPhraseIntervalMinutes = 20
)

// allowedPhraseIntervalMinutes は一言の間隔 (分) として受け付ける値。どれも 24 時間を割り切り、日をまたいでも区切りがずれない。
var allowedPhraseIntervalMinutes = []int{20, 30, 60, 90, 120}

// newPhraseID は一言の識別子を作る。
var newPhraseID = uuid.NewString

// migratePhrases は、移行の前の記録の古い項目 (テンプレートと今の文言) を一言の一覧へ変換する。移行済みならそのまま返す。
// 一言の並びはテンプレートの文言、今の文言の順で、今の文言 (同じ文を 1 件にまとめた後) の先頭 3 件だけを毎回にする。
// 古い項目は書き換えないので、一言の一覧の無いバージョンへ backend を切り戻しても、古い項目で投稿を続けられる。
// ただし切り戻したバージョンが記録を保存すると (自動のオフを含む) Phrases と PhrasesMigrated は記録から消え、
// このバージョンで再び動かしたときに古い項目から移行し直す。切り戻していた間に登録・変更した一言は引き継がない。
func migratePhrases(s port.BotSettings) port.BotSettings {
	if s.PhrasesMigrated {
		return s
	}
	interval := scheduleInterval(s)
	// 今の間隔のうち 10 分と 15 分は新しい選択肢に無いので、最も短い 20 分にする。
	if !slices.Contains(allowedPhraseIntervalMinutes, interval) {
		interval = DefaultPhraseIntervalMinutes
	}
	current := uniqueTrimmed(scheduleMessages(s))
	always := map[string]bool{}
	for _, m := range current[:min(len(current), MaxActiveBotPhrases)] {
		always[m] = true
	}

	var texts []string
	for _, t := range templatesOrDefault(s.Templates) {
		texts = append(texts, t.Messages...)
	}
	texts = uniqueTrimmed(append(texts, current...))

	phrases := make([]port.BotPhrase, 0, len(texts))
	for _, text := range texts {
		usage := port.PhraseUsageOff
		if always[text] {
			usage = port.PhraseUsageAlways
		}
		// 変えた時刻には、古い項目の文言と間隔を保存した時刻を引き継ぐ。
		phrases = append(phrases, port.BotPhrase{ID: newPhraseID(), Text: text, IntervalMinutes: interval, Usage: usage, ChangedAt: s.ConfigSavedAt})
	}
	s.Phrases = phrases
	s.PhrasesMigrated = true
	return s
}

// uniqueTrimmed は前後の空白を除き、空の文と 2 件目以降の同じ文を除いた一覧を返す。
func uniqueTrimmed(texts []string) []string {
	out := make([]string, 0, len(texts))
	for _, t := range texts {
		t = strings.TrimSpace(t)
		if t == "" || slices.Contains(out, t) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func invalidPhrase(msg string) error {
	return &domain.APIError{Code: domain.ErrCodeInvalidArgument, Message: msg}
}

// cleanPhraseText は前後の空白を除いた文を返す。空か長すぎる文は invalid_argument を返す。
func cleanPhraseText(text string) (string, error) {
	t := strings.TrimSpace(text)
	if t == "" {
		return "", invalidPhrase("一言が空です")
	}
	if utf8.RuneCountInString(t) > MaxScheduledMessageRunes {
		return "", invalidPhrase(fmt.Sprintf("一言は %d 文字以内にしてください", MaxScheduledMessageRunes))
	}
	return t, nil
}

// clean は送られた項目を検証し、文を前後の空白を除いた値に置き換えた変更を返す。
func (c PhraseChange) clean() (PhraseChange, error) {
	if err := validatePhraseInterval(c.IntervalMinutes); err != nil {
		return c, err
	}
	if err := validatePhraseUsage(c.Usage); err != nil {
		return c, err
	}
	if c.Text == nil {
		return c, nil
	}
	t, err := cleanPhraseText(*c.Text)
	c.Text = &t
	return c, err
}

// validatePhraseInterval は、送られた間隔が選択肢に無ければ invalid_argument を返す。省略 (nil) は検証しない。
func validatePhraseInterval(minutes *int) error {
	if minutes != nil && !slices.Contains(allowedPhraseIntervalMinutes, *minutes) {
		return invalidPhrase("間隔は 20・30・60・90・120 分のどれかにしてください")
	}
	return nil
}

// validatePhraseUsage は、送られた使い方が 3 つの値のどれでもなければ invalid_argument を返す。省略 (nil) は検証しない。
func validatePhraseUsage(u *port.PhraseUsage) error {
	if u == nil {
		return nil
	}
	switch *u {
	case port.PhraseUsageOff, port.PhraseUsageOnce, port.PhraseUsageAlways:
		return nil
	}
	return invalidPhrase("使い方は off・once・always のどれかにしてください")
}

// checkSameText は、識別子が exceptID 以外の一言に同じ文があれば invalid_argument を返す。text は前後の空白を除いた文を渡す。
func checkSameText(phrases []port.BotPhrase, text, exceptID string) error {
	if slices.ContainsFunc(phrases, func(p port.BotPhrase) bool { return p.ID != exceptID && strings.TrimSpace(p.Text) == text }) {
		return invalidPhrase("同じ一言がすでに登録されています")
	}
	return nil
}

// checkUsageChange は、使い方を from から to へ変えてよいかを判定する。使う一言の件数は、毎回と今回の一言を合わせて集計する。
func checkUsageChange(phrases []port.BotPhrase, from, to port.PhraseUsage) error {
	if from == to || to == port.PhraseUsageOff {
		return nil
	}
	// 今回から毎回への変更は、使う一言の件数が変わらないので上限を確かめない。
	if from == port.PhraseUsageOnce {
		return nil
	}
	if from == port.PhraseUsageAlways {
		return invalidPhrase("毎回使う一言は今回だけにできません。使わないにしてから今回を指定してください")
	}
	if countActivePhrases(phrases) >= MaxActiveBotPhrases {
		return invalidPhrase(fmt.Sprintf("使う一言は %d 件までです。ほかの一言を使わないにしてから指定してください", MaxActiveBotPhrases))
	}
	return nil
}

// countActivePhrases は使う一言 (毎回と今回) の件数を返す。紐付けの無い今回の一言も含める。
func countActivePhrases(phrases []port.BotPhrase) int {
	n := 0
	for _, p := range phrases {
		if p.Usage != port.PhraseUsageOff {
			n++
		}
	}
	return n
}

func isOncePhrase(p port.BotPhrase) bool { return p.Usage == port.PhraseUsageOnce }

// syncOncePhrases は、今回の一言の紐付けを配信の状態に合わせた記録と、記録が変わったかを返す。
// 紐付けた配信が配信中でなくなったら (終了・リセット・別の配信・次の予約)、今回の一言を全部使わないにして紐付けを消す。
func syncOncePhrases(s port.BotSettings, st domain.LiveState) (port.BotSettings, bool) {
	if !slices.ContainsFunc(s.Phrases, isOncePhrase) {
		changed := s.OnceVideoID != ""
		s.OnceVideoID = ""
		return s, changed
	}
	if s.OnceVideoID == "" {
		// 予約中と待機中は紐付ける配信が決まっていないので、配信が始まるまで紐付けない。
		// 画面を一度も開かずに配信が終わると紐付けないまま残り、次の配信で使う。その配信では投稿も起きていないので受け入れる。
		if st.Status != domain.StatusActive || st.VideoID == "" {
			return s, false
		}
		s.OnceVideoID = st.VideoID
		return s, true
	}
	if st.Status == domain.StatusActive && st.VideoID == s.OnceVideoID {
		return s, false
	}
	// 同じ配信へ切り替え直したときに YouTube の API がエラーを返すと、待機中になって解除する。頻度が低く、使い方を指定し直せば済むので受け入れる。
	// メモリの保存先は読み出した一覧と同じ配列を参照しているので、複製してから書き換える。
	phrases := slices.Clone(s.Phrases)
	for i := range phrases {
		if isOncePhrase(phrases[i]) {
			phrases[i].Usage = port.PhraseUsageOff
		}
	}
	s.Phrases, s.OnceVideoID = phrases, ""
	return s, true
}
