// Package queue sends messages to SQS, the message queue of AWS, and reads them.
package queue

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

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
	Trace   string    `json:"traceparent,omitempty"`
}

// SQS sends messages to one queue and reads them from it.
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
	body, err := json.Marshal(message{ID: f.ID, ClubID: f.ClubID, CourtID: f.CourtID, Start: f.Start.UTC(), End: f.End.UTC(), Trace: f.Trace})
	if err != nil {
		return fmt.Errorf("queue: message %d: %w", f.ID, err)
	}
	_, err = q.client.SendMessage(ctx, &sqs.SendMessageInput{QueueUrl: aws.String(q.url), MessageBody: aws.String(string(body))})
	if err != nil {
		return fmt.Errorf("queue: send message %d: %w", f.ID, err)
	}
	return nil
}

// Received is a message that was read. SQS hides it for 30 seconds and shows it again
// after that, unless it is deleted by its Receipt.
type Received struct {
	Court   store.FreedCourt
	Receipt string
}

// Receive returns up to 10 messages. If there are none, it waits for them for a second.
// It may return both messages and an error: the error is then about those that cannot be
// read, they stay in the queue.
func (q *SQS) Receive(ctx context.Context) ([]Received, error) {
	out, err := q.client.ReceiveMessage(ctx, &sqs.ReceiveMessageInput{
		QueueUrl: aws.String(q.url), MaxNumberOfMessages: 10,
		// Long polling: without it SQS asks only some of its servers and may miss a message.
		WaitTimeSeconds: 1,
	})
	if err != nil {
		return nil, fmt.Errorf("queue: receive: %w", err)
	}
	var list []Received
	var bad []error
	for _, m := range out.Messages {
		var b message
		if err := json.Unmarshal([]byte(aws.ToString(m.Body)), &b); err != nil {
			bad = append(bad, fmt.Errorf("queue: message %s: %w", aws.ToString(m.MessageId), err))
			continue
		}
		if b.ClubID <= 0 { // {} is JSON too
			bad = append(bad, fmt.Errorf("queue: message %s: no club_id", aws.ToString(m.MessageId)))
			continue
		}
		list = append(list, Received{
			Court:   store.FreedCourt{ID: b.ID, ClubID: b.ClubID, CourtID: b.CourtID, Start: b.Start, End: b.End, Trace: b.Trace},
			Receipt: aws.ToString(m.ReceiptHandle),
		})
	}
	return list, errors.Join(bad...) // nil if there are no bad ones
}

// Delete removes a message for good: its work is done.
func (q *SQS) Delete(ctx context.Context, receipt string) error {
	_, err := q.client.DeleteMessage(ctx, &sqs.DeleteMessageInput{QueueUrl: aws.String(q.url), ReceiptHandle: aws.String(receipt)})
	if err != nil {
		return fmt.Errorf("queue: delete: %w", err)
	}
	return nil
}

// Length returns how many messages are in the queue: those that can be read now and those
// that were read and are hidden for 30 seconds. SQS says that the numbers are approximate.
func (q *SQS) Length(ctx context.Context) (int64, error) {
	names := []types.QueueAttributeName{
		types.QueueAttributeNameApproximateNumberOfMessages,
		types.QueueAttributeNameApproximateNumberOfMessagesNotVisible,
	}
	out, err := q.client.GetQueueAttributes(ctx, &sqs.GetQueueAttributesInput{QueueUrl: aws.String(q.url), AttributeNames: names})
	if err != nil {
		return 0, fmt.Errorf("queue: length: %w", err)
	}
	var total int64
	for _, name := range names {
		n, err := strconv.ParseInt(out.Attributes[string(name)], 10, 64) // SQS sends them as strings
		if err != nil {
			return 0, fmt.Errorf("queue: length: %s: %w", name, err)
		}
		total += n
	}
	return total, nil
}
