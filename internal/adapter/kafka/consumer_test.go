package kafka

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	gokafka "github.com/segmentio/kafka-go"
)

type fakeReader struct {
	messages  []gokafka.Message
	fetchErr  error
	commits   []gokafka.Message
	commitErr error
	closed    bool
}

func (r *fakeReader) FetchMessage(context.Context) (gokafka.Message, error) {
	if len(r.messages) == 0 {
		if r.fetchErr != nil {
			return gokafka.Message{}, r.fetchErr
		}
		return gokafka.Message{}, errors.New("no more messages")
	}
	msg := r.messages[0]
	r.messages = r.messages[1:]
	return msg, nil
}

func (r *fakeReader) CommitMessages(_ context.Context, messages ...gokafka.Message) error {
	if r.commitErr != nil {
		return r.commitErr
	}
	r.commits = append(r.commits, messages...)
	return nil
}

func (r *fakeReader) Close() error {
	r.closed = true
	return nil
}

type fakePublisher struct {
	topics []string
	values [][]byte
	err    error
}

func (p *fakePublisher) Publish(_ context.Context, topic string, value []byte) error {
	if p.err != nil {
		return p.err
	}
	p.topics = append(p.topics, topic)
	p.values = append(p.values, append([]byte(nil), value...))
	return nil
}

var errTestDone = errors.New("test done")

func testConsumer(reader messageReader, dlq messagePublisher) *Consumer {
	return &Consumer{
		reader:     reader,
		dlq:        dlq,
		dlqTopic:   "test_dlq",
		attempts:   3,
		retryDelay: time.Millisecond,
	}
}

func TestConsumeCommitsAfterSuccess(t *testing.T) {
	reader := &fakeReader{
		messages: []gokafka.Message{{Value: []byte("one")}, {Value: []byte("two")}},
		fetchErr: errTestDone,
	}
	dlq := &fakePublisher{}
	var handled []string
	err := testConsumer(reader, dlq).Consume(context.Background(), func(_ context.Context, value []byte) error {
		if len(reader.commits) != len(handled) {
			t.Fatalf("message processed before previous commit: commits=%d handled=%d", len(reader.commits), len(handled))
		}
		handled = append(handled, string(value))
		return nil
	})
	if !errors.Is(err, errTestDone) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	if !reflect.DeepEqual(handled, []string{"one", "two"}) {
		t.Fatalf("unexpected handled values: %v", handled)
	}
	if len(reader.commits) != 2 {
		t.Fatalf("expected 2 commits, got %d", len(reader.commits))
	}
	if len(dlq.topics) != 0 {
		t.Fatalf("unexpected DLQ messages: %v", dlq.topics)
	}
}

func TestConsumeRetriesAndSucceeds(t *testing.T) {
	reader := &fakeReader{
		messages: []gokafka.Message{{Value: []byte("value")}},
		fetchErr: errTestDone,
	}
	dlq := &fakePublisher{}
	calls := 0
	err := testConsumer(reader, dlq).Consume(context.Background(), func(context.Context, []byte) error {
		calls++
		if calls < 3 {
			return errors.New("temporary")
		}
		return nil
	})
	if !errors.Is(err, errTestDone) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts, got %d", calls)
	}
	if len(reader.commits) != 1 {
		t.Fatalf("expected 1 commit, got %d", len(reader.commits))
	}
	if len(dlq.topics) != 0 {
		t.Fatalf("unexpected DLQ messages: %v", dlq.topics)
	}
}

func TestConsumeSendsFailedMessageToDLQ(t *testing.T) {
	reader := &fakeReader{
		messages: []gokafka.Message{{Value: []byte("bad")}},
		fetchErr: errTestDone,
	}
	dlq := &fakePublisher{}
	calls := 0
	err := testConsumer(reader, dlq).Consume(context.Background(), func(context.Context, []byte) error {
		calls++
		return errors.New("permanent")
	})
	if !errors.Is(err, errTestDone) {
		t.Fatalf("expected sentinel error, got %v", err)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts, got %d", calls)
	}
	if !reflect.DeepEqual(dlq.topics, []string{"test_dlq"}) || !reflect.DeepEqual(dlq.values, [][]byte{[]byte("bad")}) {
		t.Fatalf("unexpected DLQ publish: topics=%v values=%q", dlq.topics, dlq.values)
	}
	if len(reader.commits) != 1 {
		t.Fatalf("expected offset commit after DLQ publish, got %d", len(reader.commits))
	}
}

func TestConsumeDLQPublishError(t *testing.T) {
	reader := &fakeReader{messages: []gokafka.Message{{Value: []byte("bad")}}, fetchErr: errTestDone}
	dlq := &fakePublisher{err: errors.New("dlq unavailable")}
	err := testConsumer(reader, dlq).Consume(context.Background(), func(context.Context, []byte) error {
		return errors.New("permanent")
	})
	if err == nil || errors.Is(err, errTestDone) {
		t.Fatalf("expected DLQ error, got %v", err)
	}
	if len(reader.commits) != 0 {
		t.Fatalf("offset must not be committed when DLQ publish fails: %d", len(reader.commits))
	}
}

func TestConsumeCommitError(t *testing.T) {
	reader := &fakeReader{
		messages:  []gokafka.Message{{Value: []byte("value")}},
		fetchErr:  errTestDone,
		commitErr: errors.New("commit failed"),
	}
	err := testConsumer(reader, &fakePublisher{}).Consume(context.Background(), func(context.Context, []byte) error {
		return nil
	})
	if err == nil || errors.Is(err, errTestDone) {
		t.Fatalf("expected commit error, got %v", err)
	}
}

func TestConsumeStopsOnContextCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reader := &fakeReader{fetchErr: context.Canceled}
	if err := testConsumer(reader, &fakePublisher{}).Consume(ctx, func(context.Context, []byte) error {
		t.Fatal("handler must not be called")
		return nil
	}); err != nil {
		t.Fatalf("expected nil on context cancel, got %v", err)
	}
}

func TestConsumeReturnsFetchError(t *testing.T) {
	want := errors.New("broker unavailable")
	reader := &fakeReader{fetchErr: want}
	if err := testConsumer(reader, &fakePublisher{}).Consume(context.Background(), func(context.Context, []byte) error {
		return nil
	}); !errors.Is(err, want) {
		t.Fatalf("expected %v, got %v", want, err)
	}
}

func TestConsumerClose(t *testing.T) {
	reader := &fakeReader{}
	consumer := testConsumer(reader, &fakePublisher{})
	if err := consumer.Close(); err != nil {
		t.Fatal(err)
	}
	if !reader.closed {
		t.Fatal("reader was not closed")
	}
}
