package protocb

import (
	"encoding/json"
	"testing"
	"testing/synctest"

	"github.com/couchbase/gocb"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type storedDocument struct {
	key  string
	data []byte
}

// Only the external bucket operation is replaced. Submission, encoding and the
// recovery barrier run through the production ProviderState methods.
type recordingBucket struct {
	*gocb.Bucket
	entered   chan storedDocument
	release   chan struct{}
	completed []storedDocument
}

func (bucket *recordingBucket) Insert(key string, value interface{}, _ uint32) (gocb.Cas, error) {
	data, _, err := (transcoder{}).Encode(value)
	if err != nil {
		return 0, err
	}
	document := storedDocument{key: key, data: data}
	bucket.entered <- document
	<-bucket.release
	bucket.completed = append(bucket.completed, document)
	return 0, nil
}

func TestAsyncPersistenceBackpressureAndRecoveryDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := &recordingBucket{
			entered: make(chan storedDocument, 2),
			release: make(chan struct{}),
		}
		provider := &Provider{async: true, bucket: bucket, writeSlot: make(chan struct{}, 1)}
		first := provider.GetState()
		second := provider.GetState()
		first.PersistEvent("actor", 0, wrapperspb.String("event"))
		document := <-bucket.entered
		require.Equal(t, "actor-event-0000000000", document.key)
		var wire struct {
			Type       string `json:"type"`
			EventIndex int    `json:"eventIndex"`
			DocType    string `json:"doctype"`
			Event      struct {
				Value string `json:"value"`
			} `json:"event"`
		}
		require.NoError(t, json.Unmarshal(document.data, &wire))
		require.Equal(t, "google.protobuf.StringValue", wire.Type)
		require.Equal(t, "event", wire.DocType)
		require.Equal(t, "event", wire.Event.Value)
		require.Zero(t, wire.EventIndex)

		drained := make(chan struct{})
		go func() {
			// A replacement actor obtains a new state before replaying.
			provider.GetState().Restart()
			close(drained)
		}()
		submitted := make(chan struct{})
		go func() {
			second.PersistSnapshot("actor", 1, wrapperspb.String("snapshot"))
			close(submitted)
		}()
		synctest.Wait()
		select {
		case <-drained:
			t.Fatal("recovery returned before the event write completed")
		default:
		}
		select {
		case <-submitted:
			t.Fatal("a second write was admitted while storage was blocked")
		default:
		}
		bucket.release <- struct{}{}
		<-submitted
		document = <-bucket.entered
		require.Equal(t, "actor-snapshot-0000000001", document.key)
		bucket.release <- struct{}{}
		<-drained
		second.Restart()
		require.Len(t, bucket.completed, 2)
	})
}

func TestSynchronousPersistenceCompletesBeforeReturn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		bucket := &recordingBucket{entered: make(chan storedDocument, 1), release: make(chan struct{})}
		state := (&Provider{bucket: bucket}).GetState()
		returned := make(chan struct{})
		go func() {
			state.PersistEvent("actor", 0, wrapperspb.String("event"))
			close(returned)
		}()
		<-bucket.entered
		synctest.Wait()
		select {
		case <-returned:
			t.Fatal("synchronous persistence returned before storage completed")
		default:
		}
		bucket.release <- struct{}{}
		<-returned
		require.Len(t, bucket.completed, 1)
	})
}
