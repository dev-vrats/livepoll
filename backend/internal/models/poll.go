package models

import (
	"time"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

const (
	PollStatusOpen   = "open"
	PollStatusClosed = "closed"
)

type PollOption struct {
	ID   string `bson:"id" json:"id"`
	Text string `bson:"text" json:"text"`
}

type Poll struct {
	ID        primitive.ObjectID `bson:"_id" json:"id"`
	OwnerID   primitive.ObjectID `bson:"ownerId" json:"ownerId"`
	Title     string             `bson:"title" json:"title"`
	Options   []PollOption       `bson:"options" json:"options"`
	Status    string             `bson:"status" json:"status"`
	CreatedAt time.Time          `bson:"createdAt" json:"createdAt"`
	ClosesAt  *time.Time         `bson:"closesAt,omitempty" json:"closesAt,omitempty"`
}

type OptionResult struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Count int64  `json:"count"`
}

type PollView struct {
	ID         string         `json:"id"`
	OwnerID    string         `json:"ownerId"`
	Title      string         `json:"title"`
	Options    []OptionResult `json:"options"`
	Status     string         `json:"status"`
	TotalVotes int64          `json:"totalVotes"`
	CreatedAt  time.Time      `json:"createdAt"`
	ClosesAt   *time.Time     `json:"closesAt,omitempty"`
}

func (p *Poll) EffectiveStatus(now time.Time) string {
	if p.Status == PollStatusClosed {
		return PollStatusClosed
	}
	if p.ClosesAt != nil && !now.Before(*p.ClosesAt) {
		return PollStatusClosed
	}
	return PollStatusOpen
}

func NewPollView(p *Poll, counts map[string]int64, now time.Time) *PollView {
	results := make([]OptionResult, len(p.Options))
	var total int64

	for i, opt := range p.Options {
		count := counts[opt.ID]
		results[i] = OptionResult{
			ID:    opt.ID,
			Text:  opt.Text,
			Count: count,
		}
		total += count
	}

	return &PollView{
		ID:         p.ID.Hex(),
		OwnerID:    p.OwnerID.Hex(),
		Title:      p.Title,
		Options:    results,
		Status:     p.EffectiveStatus(now),
		TotalVotes: total,
		CreatedAt:  p.CreatedAt,
		ClosesAt:   p.ClosesAt,
	}
}
