package protocb

import (
	"log"

	"github.com/couchbase/gocb"
	"google.golang.org/protobuf/proto"
)

type cbState struct {
	*Provider
}

// Restart waits for previously admitted writes, including writes submitted by a
// previous actor incarnation through another state from the same provider.
func (state *cbState) Restart() {
	if state.async {
		state.writeSlot <- struct{}{}
		<-state.writeSlot
	}
}

// GetEvents replays consecutive events in index order. The existing Couchbase
// range includes its end; zero end means the largest supported persisted key.
func (state *cbState) GetEvents(actorName string, eventIndexStart int, eventIndexEnd int, callback func(event interface{})) {
	q := gocb.NewN1qlQuery("SELECT b.* FROM `" + state.bucketName + "` b WHERE meta(b).id >= $1 and meta(b).id <= $2 ORDER BY b.eventIndex ASC")
	q.Consistency(gocb.RequestPlus)

	// read all
	if eventIndexEnd == 0 {
		eventIndexEnd = 9999999999
	}

	var p []interface{}
	p = append(p, formatEventKey(actorName, eventIndexStart))
	p = append(p, formatEventKey(actorName, eventIndexEnd))

	rows, err := state.bucket.ExecuteN1qlQuery(q, p)
	if err != nil {
		log.Fatalf("Error executing N1ql: %v", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			log.Fatalf("Error closing gocb reader: %v", err)
		}
	}()

	var row envelope
	i := eventIndexStart
	for rows.Next(&row) {
		e := row.message()
		if row.EventIndex != i {
			log.Printf("%v, Invalid actor state, missing event %v", actorName, i)
			return
		}
		callback(e)
		i++
	}
}

// GetSnapshot returns the most recent snapshot for an actor.
func (state *cbState) GetSnapshot(actorName string) (snapshot interface{}, eventIndex int, ok bool) {
	q := gocb.NewN1qlQuery("SELECT b.* FROM `" + state.bucketName + "` b WHERE meta(b).id >= $1 and meta(b).id <= $2 order by b.eventIndex desc limit 1")
	q.Consistency(gocb.RequestPlus)

	var p []interface{}
	p = append(p, formatSnapshotKey(actorName, 0))
	p = append(p, formatSnapshotKey(actorName, 9999999999))

	rows, err := state.bucket.ExecuteN1qlQuery(q, p)
	if err != nil {
		log.Fatalf("Error executing N1ql: %v", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			log.Fatalf("Error closing gocb reader: %v", err)
		}
	}()

	var row envelope
	if rows.Next(&row) {
		return row.message(), row.EventIndex, true
	}
	return nil, 0, false
}

// GetSnapshotInterval returns the configured automatic snapshot interval.
func (provider *Provider) GetSnapshotInterval() int {
	return provider.snapshotInterval
}

// PersistEvent stores an event using the existing persisted key and envelope.
func (state *cbState) PersistEvent(actorName string, eventIndex int, event proto.Message) {
	key := formatEventKey(actorName, eventIndex)
	envelope := newEnvelope(event, "event", eventIndex)
	state.persistEnvelope(key, envelope)
}

// DeleteEvents is unsupported by this provider and panics.
func (state *cbState) DeleteEvents(actorName string, inclusiveToIndex int) {
	panic("protocb: event deletion is not supported")
}

// PersistSnapshot stores a snapshot using the existing persisted key and envelope.
func (state *cbState) PersistSnapshot(actorName string, eventIndex int, snapshot proto.Message) {
	key := formatSnapshotKey(actorName, eventIndex)
	envelope := newEnvelope(snapshot, "snapshot", eventIndex)
	state.persistEnvelope(key, envelope)
}

// DeleteSnapshots is unsupported by this provider and panics.
func (state *cbState) DeleteSnapshots(actorName string, inclusiveToIndex int) {
	panic("protocb: snapshot deletion is not supported")
}

func (state *cbState) persistEnvelope(key string, envelope *envelope) {
	// Admission precedes goroutine creation: slow storage applies backpressure
	// to producers instead of accumulating an unbounded queue of write work.
	if state.async {
		state.writeSlot <- struct{}{}
	}
	persist := func() {
		if state.async {
			defer func() { <-state.writeSlot }()
		}
		_, err := state.bucket.Insert(key, envelope, 0)
		if err != nil {
			log.Fatal(err)
		}
	}
	if state.async {
		go persist()
	} else {
		persist()
	}
}
