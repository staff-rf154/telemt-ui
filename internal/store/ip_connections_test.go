package store

import (
	"context"
	"testing"
	"time"
)

func TestInsertIPHistoryKeepsEveryConnection(t *testing.T) {
	s := openTest(t, Options{})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	client, err := s.CreateClient(ctx, Client{Username: "alice", Enabled: true})
	if err != nil {
		t.Fatalf("create client: %v", err)
	}
	first := time.Unix(1_700_000_000, 0).UTC()
	second := first.Add(10 * time.Minute)
	id1, err := s.InsertIPHistory(ctx, IPRecord{ClientID: client.ID, IP: "203.0.113.10", FirstSeen: first, LastSeen: first})
	if err != nil {
		t.Fatalf("insert first: %v", err)
	}
	id2, err := s.InsertIPHistory(ctx, IPRecord{ClientID: client.ID, IP: "203.0.113.10", FirstSeen: second, LastSeen: second})
	if err != nil {
		t.Fatalf("insert second: %v", err)
	}
	if id1 == id2 || id1 == 0 || id2 == 0 {
		t.Fatalf("ids = %d, %d", id1, id2)
	}
	touched := second.Add(time.Minute)
	if err := s.TouchIPHistory(ctx, id2, touched); err != nil {
		t.Fatalf("touch: %v", err)
	}
	items, err := s.ListIPHistory(ctx, client.ID, 10, 0)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("connections = %d, want 2", len(items))
	}
	if items[0].ID != id2 || !items[0].LastSeen.Equal(touched) {
		t.Fatalf("latest row = %+v", items[0])
	}
	if items[1].ID != id1 || !items[1].FirstSeen.Equal(first) {
		t.Fatalf("older row = %+v", items[1])
	}
	got, err := s.GetClientByUsername(ctx, "alice")
	if err != nil {
		t.Fatalf("get client: %v", err)
	}
	if got.UniqueIPs != 1 {
		t.Fatalf("unique_ips = %d, want 1", got.UniqueIPs)
	}
}
