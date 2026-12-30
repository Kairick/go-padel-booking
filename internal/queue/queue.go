// Package queue sends messages to SQS, the message queue of AWS.
package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/Kairick/go-padel-booking/internal/store"
)

// message is the body of a message: a court became free for this time. It may come
// twice, with the same id.
type message struct {
	ID      int64     `json:"id"` // of the row in outbox
	ClubID  int64     `json:"club_id"`
	CourtID int64     `json:"court_id"`
	Start   time.Time `json:"start"` // UTC
	End     time.Time `json:"end"`
}

// SQS sends messages to one queue.
type SQS struct {
	client *sqs.Client
	url    string
}

// New returns an SQS for the queue with this URL. The address of AWS, the region and
// the keys come from the usual AWS_* variables, as in boto3: with them the same code
// works with the local emulator. It does not call AWS yet.
func New(ctx context.Context, queueURL string) (*SQS, error) {
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		return nil, fmt.Errorf("queue: AWS settings: %w", err)
	}
	return &SQS{client: sqs.NewFromConfig(cfg), url: queueURL}, nil
}

// Send puts one freed court into the queue. nil means SQS has stored it. The library
// repeats a failed request by itself: ctx must have a deadline.
func (q *SQS) Send(ctx context.Context, f store.FreedCourt) error {
	body, err := json.Marshal(message{ID: f.ID, ClubID: f.ClubID, CourtID: f.CourtID, Start: f.Start.UTC(), End: f.End.UTC()})
	if err != nil {
		return fmt.Errorf("queue: message %d: %w", f.ID, err)
	}
	_, err = q.client.SendMessage(ctx, &sqs.SendMessageInput{QueueUrl: aws.String(q.url), MessageBody: aws.String(string(body))})
	if err != nil {
		return fmt.Errorf("queue: send message %d: %w", f.ID, err)
	}
	return nil
}
