package queue

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Kairick/go-padel-booking/internal/store"
)

// setAWS points the library at a fake AWS, by the same variables as in compose.yaml.
func setAWS(t *testing.T, url string) {
	t.Helper()
	for k, v := range map[string]string{
		"AWS_ENDPOINT_URL": url, "AWS_REGION": "us-east-1", "AWS_ACCESS_KEY_ID": "test", "AWS_SECRET_ACCESS_KEY": "test",
		"AWS_CONFIG_FILE": "/dev/null", "AWS_SHARED_CREDENTIALS_FILE": "/dev/null", "AWS_MAX_ATTEMPTS": "1",
		"AWS_PROFILE": "", "AWS_CA_BUNDLE": "",
	} {
		t.Setenv(k, v)
	}
}

func TestSend(t *testing.T) {
	const queueURL = "https://sqs.example/1/freed-courts"
	var target string
	var got struct{ QueueUrl, MessageBody string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		target = r.Header.Get("X-Amz-Target")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Error(err)
		}
		sum := md5.Sum([]byte(got.MessageBody)) // the library checks it
		w.Header().Set("Content-Type", "application/x-amz-json-1.0")
		_ = json.NewEncoder(w).Encode(map[string]string{"MessageId": "m1", "MD5OfMessageBody": hex.EncodeToString(sum[:])})
	}))
	defer srv.Close()
	setAWS(t, srv.URL)
	q, err := New(context.Background(), queueURL)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 12, 31, 19, 0, 0, 0, time.FixedZone("Batumi", 4*3600))
	if err := q.Send(context.Background(), store.FreedCourt{ID: 7, ClubID: 2, CourtID: 3, Start: start, End: start.Add(2 * time.Hour), Trace: "00-a-b-01"}); err != nil {
		t.Fatal(err)
	}
	want := `{"id":7,"club_id":2,"court_id":3,"start":"2026-12-31T15:00:00Z","end":"2026-12-31T17:00:00Z","traceparent":"00-a-b-01"}`
	if target != "AmazonSQS.SendMessage" || got.QueueUrl != queueURL || got.MessageBody != want {
		t.Errorf("got %s to %s: %s, want %s", target, got.QueueUrl, got.MessageBody, want)
	}
}

func TestSendFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	setAWS(t, srv.URL)
	q, err := New(context.Background(), "https://sqs.example/1/freed-courts")
	if err != nil {
		t.Fatal(err)
	}
	if err := q.Send(context.Background(), store.FreedCourt{ID: 7}); err == nil {
		t.Error("no error, though SQS has not stored the message")
	}
}

func TestReceiveAndDelete(t *testing.T) {
	var receive struct {
		QueueUrl                             string
		MaxNumberOfMessages, WaitTimeSeconds int
	}
	var deleted struct{ QueueUrl, ReceiptHandle string }
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-amz-json-1.0")
		if r.Header.Get("X-Amz-Target") == "AmazonSQS.DeleteMessage" {
			_ = json.NewDecoder(r.Body).Decode(&deleted)
			return
		}
		_ = json.NewDecoder(r.Body).Decode(&receive)
		msg := func(id, body string) map[string]string {
			sum := md5.Sum([]byte(body))
			return map[string]string{"MessageId": id, "ReceiptHandle": "r-" + id, "Body": body, "MD5OfBody": hex.EncodeToString(sum[:])}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Messages": []any{msg("m1", "not JSON"), msg("m0", "{}"),
			msg("m2", `{"id":7,"club_id":2,"court_id":3,"start":"2026-12-31T15:00:00Z","end":"2026-12-31T17:00:00Z","traceparent":"00-a-b-01"}`)}})
	}))
	defer srv.Close()
	setAWS(t, srv.URL)
	const queueURL = "https://sqs.example/1/freed-courts"
	q, err := New(context.Background(), queueURL)
	if err != nil {
		t.Fatal(err)
	}
	list, err := q.Receive(context.Background())
	if err == nil || !strings.Contains(err.Error(), "m1") || !strings.Contains(err.Error(), "m0") {
		t.Errorf("error %v, want one about the messages m1 and m0", err)
	}
	start := time.Date(2026, 12, 31, 15, 0, 0, 0, time.UTC)
	want := Received{store.FreedCourt{ID: 7, ClubID: 2, CourtID: 3, Start: start, End: start.Add(2 * time.Hour), Trace: "00-a-b-01"}, "r-m2"}
	if len(list) != 1 || list[0] != want {
		t.Errorf("got %+v, want %+v", list, want)
	}
	if receive.QueueUrl != queueURL || receive.MaxNumberOfMessages != 10 || receive.WaitTimeSeconds != 1 {
		t.Errorf("asked with %+v", receive)
	}
	if err := q.Delete(context.Background(), "r-m2"); err != nil {
		t.Fatal(err)
	}
	if deleted.QueueUrl != queueURL || deleted.ReceiptHandle != "r-m2" {
		t.Errorf("deleted %+v", deleted)
	}
}

// Both the messages that can be read and those that are hidden are counted. An answer
// without a number is an error, not a zero.
func TestLength(t *testing.T) {
	const visible, hidden = "ApproximateNumberOfMessages", "ApproximateNumberOfMessagesNotVisible"
	for _, tt := range []struct {
		name   string
		answer map[string]string
		want   int64
		ok     bool
	}{
		{"both", map[string]string{visible: "2", hidden: "3"}, 5, true},
		{"empty", map[string]string{visible: "0", hidden: "0"}, 0, true},
		{"no hidden", map[string]string{visible: "2"}, 0, false},
		{"no answer", nil, 0, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var asked struct {
				QueueUrl       string
				AttributeNames []string
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_ = json.NewDecoder(r.Body).Decode(&asked)
				w.Header().Set("Content-Type", "application/x-amz-json-1.0")
				if tt.answer == nil {
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				_ = json.NewEncoder(w).Encode(map[string]any{"Attributes": tt.answer})
			}))
			defer srv.Close()
			setAWS(t, srv.URL)
			const queueURL = "https://sqs.example/1/freed-courts"
			q, err := New(context.Background(), queueURL)
			if err != nil {
				t.Fatal(err)
			}
			n, err := q.Length(context.Background())
			if n != tt.want || (err == nil) != tt.ok {
				t.Errorf("got %d, %v, want %d, ok %v", n, err, tt.want, tt.ok)
			}
			if asked.QueueUrl != queueURL || strings.Join(asked.AttributeNames, " ") != visible+" "+hidden {
				t.Errorf("asked for %+v", asked)
			}
		})
	}
}
