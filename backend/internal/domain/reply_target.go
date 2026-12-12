package domain

import "time"

// ReplyTarget は自動返信の対象としてフラグを設定した視聴者を表す。
type ReplyTarget struct {
	ChannelID string    `json:"channelId"`
	SetAt     time.Time `json:"setAt"`
}

// ReplyTargetDoc はフラグの記録全体を表す。配信をまたいで 1 つだけ存在する。
type ReplyTargetDoc struct {
	Targets []ReplyTarget `json:"targets"`
}
