package protocb

import (
	"log"

	"github.com/asynkron/protoactor-go/actor"
	"github.com/asynkron/protoactor-go/persistence"
	"github.com/couchbase/gocb"
)

type bucketStore interface {
	Insert(key string, value interface{}, expiry uint32) (gocb.Cas, error)
	ExecuteN1qlQuery(query *gocb.N1qlQuery, params interface{}) (gocb.QueryResults, error)
}

// Provider stores actor events and snapshots in Couchbase. It must not be copied after use.
type Provider struct {
	async            bool
	bucket           bucketStore
	bucketName       string
	snapshotInterval int
	writeSlot        chan struct{}
}

// GetState creates a persistence state sharing the provider's recovery barrier.
func (provider *Provider) GetState() persistence.ProviderState {
	return &cbState{
		Provider: provider,
	}
}

// New connects to Couchbase. The actor system parameter is retained for API compatibility.
func New(_ *actor.ActorSystem, bucketName string, baseURL string, options ...CouchbaseOption) *Provider {
	cluster, err := gocb.Connect(baseURL)
	if err != nil {
		log.Fatalf("Error connecting:  %v", err)
	}
	bucket, err := cluster.OpenBucketWithMt(bucketName, "")
	if err != nil {
		log.Fatalf("Error getting bucket:  %v", err)
	}
	bucket.SetTranscoder(transcoder{})

	config := &couchbaseConfig{}
	for _, option := range options {
		option(config)
	}

	provider := &Provider{
		snapshotInterval: config.snapshotInterval,
		async:            config.async,
		bucket:           bucket,
		bucketName:       bucketName,
	}
	if config.async {
		provider.writeSlot = make(chan struct{}, 1)
	}

	return provider
}
