package notify

import (
	"context"
	"sync"
	"testing"
)

func TestVAPIDStoreCreatesOneKeyAcrossConcurrentFirstUses(t *testing.T) {
	truncateAllTables(t)
	enc := workerEncrypter(t)

	// Several instances, each with its own store, need the key at once.
	const instances = 8
	got := make([]VAPIDKeys, instances)
	errs := make([]error, instances)
	var wg sync.WaitGroup
	for i := range instances {
		wg.Go(func() {
			got[i], errs[i] = NewVAPIDStore(testDB, enc).Keys(context.Background())
		})
	}
	wg.Wait()
	for i := range instances {
		if errs[i] != nil {
			t.Fatalf("instance %d: %v", i, errs[i])
		}
		if got[i] != got[0] {
			t.Fatalf("instance %d got a different key", i)
		}
	}
	if got[0].Public == "" || got[0].Private == "" {
		t.Fatalf("empty key: %+v", got[0])
	}

	// A restart reads the same key; the private key is stored encrypted.
	again, err := NewVAPIDStore(testDB, enc).Keys(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if again != got[0] {
		t.Fatal("a new store read a different key")
	}
	var stored string
	if err := testDB.NewRaw(`SELECT encrypted_private_key FROM vapid_keys`).Scan(context.Background(), &stored); err != nil {
		t.Fatal(err)
	}
	if stored == got[0].Private {
		t.Fatal("the private key is stored in the clear")
	}
}
