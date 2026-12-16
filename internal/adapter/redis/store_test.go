package redis

import (
	"context"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func newTestStore(t *testing.T) (*Store, *miniredis.Miniredis) {
	t.Helper()
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(context.Background(), server.Addr())
	if err != nil {
		server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		store.Close()
		server.Close()
	})
	return store, server
}

func sortedInts(values []int) []int {
	out := append([]int(nil), values...)
	sort.Ints(out)
	return out
}

func TestOpen(t *testing.T) {
	server, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	store, err := Open(context.Background(), server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	server.Close()

	if _, err := Open(context.Background(), "127.0.0.1:1"); err == nil {
		t.Fatal("expected connection error")
	}
}

func TestReplaceIndexAndFindIDs(t *testing.T) {
	store, server := newTestStore(t)
	ctx := context.Background()

	if err := store.client.SAdd(ctx, indexPrefix+"old", 99).Err(); err != nil {
		t.Fatal(err)
	}
	if err := store.SetCached(ctx, "old-query", "[]"); err != nil {
		t.Fatal(err)
	}

	index := map[string][]int{
		"solaris": {2, 1},
		"andrei":  {1},
	}
	if err := store.ReplaceIndex(ctx, index); err != nil {
		t.Fatal(err)
	}
	if server.Exists(indexPrefix + "old") {
		t.Fatal("old index key was not removed")
	}
	if _, ok, err := store.GetCached(ctx, "old-query"); err != nil || ok {
		t.Fatalf("old cache key was not removed: ok=%v err=%v", ok, err)
	}

	ids, err := store.FindIDs(ctx, []string{"solaris"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedInts(ids); !reflect.DeepEqual(got, []int{1, 2}) {
		t.Fatalf("single word ids: %v", got)
	}

	ids, err = store.FindIDs(ctx, []string{"solaris", "andrei"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(ids, []int{1}) {
		t.Fatalf("intersection ids: %v", ids)
	}

	ids, err = store.FindIDs(ctx, []string{"missing"})
	if err != nil || len(ids) != 0 {
		t.Fatalf("missing word: ids=%v err=%v", ids, err)
	}
	ids, err = store.FindIDs(ctx, nil)
	if err != nil || len(ids) != 0 {
		t.Fatalf("empty words: ids=%v err=%v", ids, err)
	}

	if err := store.ReplaceIndex(ctx, map[string][]int{}); err != nil {
		t.Fatal(err)
	}
	ids, err = store.FindIDs(ctx, []string{"solaris"})
	if err != nil || len(ids) != 0 {
		t.Fatalf("index was not cleared: ids=%v err=%v", ids, err)
	}
}

func TestFindIDsInvalidStoredID(t *testing.T) {
	store, server := newTestStore(t)
	if _, err := server.SAdd(indexPrefix+"broken", "not-a-number"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.FindIDs(context.Background(), []string{"broken"}); err == nil {
		t.Fatal("expected invalid stored id error")
	}
}

func TestCache(t *testing.T) {
	store, server := newTestStore(t)
	ctx := context.Background()

	if _, ok, err := store.GetCached(ctx, "Solaris"); err != nil || ok {
		t.Fatalf("expected cache miss: ok=%v err=%v", ok, err)
	}
	if err := store.SetCached(ctx, "Solaris", `[{"id":1}]`); err != nil {
		t.Fatal(err)
	}
	value, ok, err := store.GetCached(ctx, "Solaris")
	if err != nil || !ok || value != `[{"id":1}]` {
		t.Fatalf("unexpected cache value: %q ok=%v err=%v", value, ok, err)
	}
	if ttl := server.TTL(cachePrefix + "Solaris"); ttl != time.Hour {
		t.Fatalf("unexpected TTL: %v", ttl)
	}

	server.FastForward(30 * time.Minute)
	if _, ok, err := store.GetCached(ctx, "Solaris"); err != nil || !ok {
		t.Fatalf("cache should still be present: ok=%v err=%v", ok, err)
	}
	if ttl := server.TTL(cachePrefix + "Solaris"); ttl != 30*time.Minute {
		t.Fatalf("TTL was extended after read: %v", ttl)
	}

	if err := store.SetCached(ctx, "Another", "[]"); err != nil {
		t.Fatal(err)
	}
	if value, ok, err := store.GetCached(ctx, "Another"); err != nil || !ok || value != "[]" {
		t.Fatalf("unexpected second cache value: %q ok=%v err=%v", value, ok, err)
	}

	server.FastForward(31 * time.Minute)
	if _, ok, err := store.GetCached(ctx, "Solaris"); err != nil || ok {
		t.Fatalf("expired cache should be a miss: ok=%v err=%v", ok, err)
	}
}

func TestAddMovieAndClearCache(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()

	if err := store.AddMovie(ctx, 5, []string{"solaris", "andrei"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMovie(ctx, 6, []string{"solaris"}); err != nil {
		t.Fatal(err)
	}
	if err := store.AddMovie(ctx, 7, nil); err != nil {
		t.Fatal(err)
	}

	ids, err := store.FindIDs(ctx, []string{"solaris"})
	if err != nil {
		t.Fatal(err)
	}
	if got := sortedInts(ids); !reflect.DeepEqual(got, []int{5, 6}) {
		t.Fatalf("unexpected ids: %v", got)
	}

	if err := store.SetCached(ctx, "solaris", "[]"); err != nil {
		t.Fatal(err)
	}
	if err := store.ClearCache(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := store.GetCached(ctx, "solaris"); err != nil || ok {
		t.Fatalf("cache was not cleared: ok=%v err=%v", ok, err)
	}
	ids, err = store.FindIDs(ctx, []string{"solaris"})
	if err != nil || len(ids) != 2 {
		t.Fatalf("index was damaged by cache clear: ids=%v err=%v", ids, err)
	}
}

func TestStoreErrorsAfterClose(t *testing.T) {
	store, _ := newTestStore(t)
	ctx := context.Background()
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	if err := store.ReplaceIndex(ctx, map[string][]int{"solaris": {1}}); err == nil {
		t.Fatal("expected ReplaceIndex error")
	}
	if _, err := store.FindIDs(ctx, []string{"solaris"}); err == nil {
		t.Fatal("expected FindIDs error")
	}
	if err := store.AddMovie(ctx, 1, []string{"solaris"}); err == nil {
		t.Fatal("expected AddMovie error")
	}
	if err := store.ClearCache(ctx); err == nil {
		t.Fatal("expected ClearCache error")
	}
	if _, _, err := store.GetCached(ctx, "solaris"); err == nil {
		t.Fatal("expected GetCached error")
	}
	if err := store.SetCached(ctx, "solaris", "[]"); err == nil {
		t.Fatal("expected SetCached error")
	}
}
