package cluster

import (
	"context"
	"log/slog"
	"testing"

	"github.com/asynkron/gofun/set"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestInformer_GetState(t *testing.T) {
	t.Parallel()

	a := func() set.Set[string] {
		return set.New[string]()
	}

	s := &MemberHeartbeat{
		ActorStatistics: &ActorStatistics{},
	}

	i := newInformer("member1", a, 3, 3, slog.Default())
	i.SetState("heartbeat", s)

	m := i.GetState("heartbeat")

	x, ok := m["member1"]

	if !ok {
		t.Error("not ok")
	}

	var s2 MemberHeartbeat
	err := x.Value.UnmarshalTo(&s2)
	if err != nil {
		t.Error("unmarshal state error")
	}
}

func TestInformer_ReceiveState(t *testing.T) {
	t.Parallel()

	a := func() set.Set[string] {
		return set.New[string]()
	}

	s := &MemberHeartbeat{
		ActorStatistics: &ActorStatistics{},
	}
	dummyValue, _ := anypb.New(s)

	i := newInformer("member1", a, 3, 3, slog.Default())
	i.SetState("heartbeat", s)

	remoteState := &GossipState{
		Members: GossipMemberStates{
			"member2": {
				Values: GossipKeyValues{
					"heartbeat": {
						Value:          dummyValue,
						SequenceNumber: 1,
					},
				},
			},
		},
	}

	i.ReceiveState(remoteState)

	m := i.GetState("heartbeat")

	var ok bool

	m1, ok := m["member1"]

	if !ok {
		t.Error("member1 is missing")
	}

	var s1 MemberHeartbeat

	err := m1.Value.UnmarshalTo(&s1)
	if err != nil {
		t.Error("unmarshal member1 state error")
	}

	// ensure we see member2 after receiving state
	m2, ok := m["member2"]

	if !ok {
		t.Error("member2 is missing")
	}

	var s2 MemberHeartbeat

	err = m2.Value.UnmarshalTo(&s2)

	if err != nil {
		t.Error("unmarshal member2 state error")
	}
}

func TestInformer_SendState(t *testing.T) {
	t.Parallel()

	a := func() set.Set[string] {
		return set.New[string]()
	}
	var recipients []string
	sendState := func(delta *MemberStateDelta, member *Member) {
		require.True(t, delta.HasState)
		recipients = append(recipients, member.Id)
		delta.CommitOffsets()
	}

	s := &MemberHeartbeat{
		ActorStatistics: &ActorStatistics{},
	}

	i := newInformer("member1", a, 3, 3, slog.Default())
	i.SetState("heartbeat", s)
	// the cluster sees two nodes. itself and member2
	i.UpdateClusterTopology(&ClusterTopology{
		Members: []*Member{
			{
				Id:   "member2",
				Host: "member2",
				Port: 123,
			},
			{
				Id:   "member1",
				Host: "member1",
				Port: 333,
			},
		},
	})

	// gossip never sends to self, so the only member we can send to is member2
	i.SendState(sendState)
	require.Equal(t, []string{"member2"}, recipients)
	i.SendState(sendState)
	require.Equal(t, []string{"member2"}, recipients, "acknowledged state must not be sent again")
}

func TestInformer_UpdateClusterTopology(t *testing.T) {
	t.Parallel()

	a := func() set.Set[string] {
		return set.New[string]()
	}

	s := &MemberHeartbeat{
		ActorStatistics: &ActorStatistics{},
	}
	i := newInformer("member1", a, 3, 3, slog.Default())
	i.SetState("heartbeat", s)
	// the cluster sees two nodes. itself and member2
	i.UpdateClusterTopology(&ClusterTopology{
		Members: []*Member{
			{
				Id:   "member2",
				Host: "member2",
				Port: 123,
			},
			{
				Id:   "member1",
				Host: "member1",
				Port: 333,
			},
		},
	})

	topologyState := i.GetState(TopologyKey)
	require.Contains(t, topologyState, "member1")
	var topology ClusterTopology
	require.NoError(t, topologyState["member1"].Value.UnmarshalTo(&topology))
	require.Len(t, topology.Members, 2)
}

func TestInformer_GetMemberStateDelta(t *testing.T) {
	t.Parallel()

	a := func() set.Set[string] {
		return set.New[string]()
	}

	i := newInformer("member1", a, 3, 3, slog.Default())
	i.SetState("value", wrapperspb.String("first"))
	first := i.GetMemberStateDelta("member2")
	require.True(t, first.HasState)
	require.Equal(t, int64(1), first.State.Members["member1"].Values["value"].SequenceNumber)
	var value wrapperspb.StringValue
	require.NoError(t, first.State.Members["member1"].Values["value"].Value.UnmarshalTo(&value))
	require.Equal(t, "first", value.Value)

	retry := i.GetMemberStateDelta("member2")
	require.True(t, retry.HasState, "preparing a delta must not acknowledge it")
	require.Equal(t, int64(1), retry.State.Members["member1"].Values["value"].SequenceNumber)

	i.SetState("value", wrapperspb.String("second"))
	second := i.GetMemberStateDelta("member2")
	require.Equal(t, int64(2), second.State.Members["member1"].Values["value"].SequenceNumber)
	first.CommitOffsets()
	require.True(t, i.GetMemberStateDelta("member2").HasState, "an older ack must not commit a newer send")
	second.CommitOffsets()
	retry.CommitOffsets()
	require.False(t, i.GetMemberStateDelta("member2").HasState, "a late ack must not roll offsets back")
	require.True(t, i.GetMemberStateDelta("member3").HasState, "each recipient has independent acknowledgements")
}

func TestInformer_ConsensusRegistrationLifecycle(t *testing.T) {
	inf := newInformer("self", func() set.Set[string] { return set.New[string]() }, 3, 3, slog.Default())
	var observed []string
	add := func(id, label string, keys ...string) {
		check := NewConsensusCheck(keys, func(*GossipState, map[string]empty) { observed = append(observed, label) })
		inf.AddConsensusCheck(id, &check)
		observed = nil // Registration also evaluates the initial state.
	}
	add("shared", "removed", "shared", "old")
	add("survivor", "survivor", "shared")
	inf.RemoveConsensusCheck("shared") // Registration ID deliberately equals a shared state key.
	inf.RemoveConsensusCheck("shared")
	inf.RemoveConsensusCheck("unknown")
	inf.CheckConsensus("shared", "old")
	require.Equal(t, []string{"survivor"}, observed)

	add("replacement", "retired", "old")
	add("replacement", "replacement", "new", "shared")
	inf.CheckConsensus("old")
	require.Empty(t, observed)
	inf.CheckConsensus("new", "shared", "new")
	require.ElementsMatch(t, []string{"replacement", "survivor"}, observed)
	inf.RemoveConsensusCheck("replacement")
	observed = nil
	inf.CheckConsensus("new", "shared")
	require.Equal(t, []string{"survivor"}, observed)
}

func TestInformer_ConsensusTracksActiveMembers(t *testing.T) {
	inf := newInformer("self", func() set.Set[string] { return set.New[string]() }, 3, 3, slog.Default())
	inf.UpdateClusterTopology(&ClusterTopology{Members: []*Member{{Id: "self"}}})
	inf.SetState("value", wrapperspb.UInt64(7))
	builder := NewConsensusCheckBuilder(slog.Default(), "value", func(value *anypb.Any) (uint64, error) {
		var number wrapperspb.UInt64Value
		err := value.UnmarshalTo(&number)
		return number.Value, err
	})
	handler, check := builder.Build()
	inf.AddConsensusCheck(handler.GetID(), check)
	value, ok := handler.TryGetConsensus(context.Background())
	require.True(t, ok)
	require.Equal(t, uint64(7), value)

	inf.UpdateClusterTopology(&ClusterTopology{Members: []*Member{{Id: "self"}, {Id: "other"}}})
	value, ok = handler.TryGetConsensus(context.Background())
	require.False(t, ok, "a joined member without a value must invalidate consensus")
	require.Nil(t, value)
	remoteValue, err := anypb.New(wrapperspb.UInt64(8))
	require.NoError(t, err)
	inf.ReceiveState(&GossipState{Members: map[string]*GossipMemberState{
		"other": {Values: map[string]*GossipKeyValue{"value": {SequenceNumber: 1, Value: remoteValue}}},
	}})
	_, ok = handler.TryGetConsensus(context.Background())
	require.False(t, ok, "different active values must not produce consensus")
	inf.UpdateClusterTopology(&ClusterTopology{Members: []*Member{{Id: "self"}}})
	value, ok = handler.TryGetConsensus(context.Background())
	require.True(t, ok, "departed members must stop affecting consensus")
	require.Equal(t, uint64(7), value)
}
