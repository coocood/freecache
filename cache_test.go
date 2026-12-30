package freecache

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	mrand "math/rand"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// mockTimer is a mock for Timer contract.
type mockTimer struct {
	nowCallsCnt uint32        // stores the number of times Now() was called
	nowCallback func() uint32 // callback to be executed inside Now()
}

// Now mock logic.
func (mock *mockTimer) Now() uint32 {
	atomic.AddUint32(&mock.nowCallsCnt, 1)
	if mock.nowCallback != nil {
		return mock.nowCallback()
	}

	return uint32(time.Now().Unix())
}

// SetNowCallback sets the callback to be executed inside Now().
// You can control the return value this way.
func (mock *mockTimer) SetNowCallback(callback func() uint32) {
	mock.nowCallback = callback
}

// nowCallsCount returns the number of times Now() was called.
func (mock *mockTimer) NowCallsCount() int {
	return int(atomic.LoadUint32(&mock.nowCallsCnt))
}

func TestFreeCache(t *testing.T) {
	cache := NewCache(1024)
	if cache.HitRate() != 0 {
		t.Error("initial hit rate should be zero")
	}
	if cache.AverageAccessTime() != 0 {
		t.Error("initial average access time should be zero")
	}
	key := []byte("abcd")
	val := []byte("efghijkl")
	err := cache.Set(key, val, 0)
	if err != nil {
		t.Error("err should be nil")
	}
	value, err := cache.Get(key)
	if err != nil || !bytes.Equal(value, val) {
		t.Error("value not equal")
	}
	affected := cache.Del(key)
	if !affected {
		t.Error("del should return affected true")
	}
	value, err = cache.Get(key)
	if err != ErrNotFound {
		t.Error("error should be ErrNotFound after being deleted")
	}
	affected = cache.Del(key)
	if affected {
		t.Error("del should not return affected true")
	}

	cache.Clear()
	n := 5000
	for i := 0; i < n; i++ {
		keyStr := fmt.Sprintf("key%v", i)
		valStr := strings.Repeat(keyStr, 10)
		err = cache.Set([]byte(keyStr), []byte(valStr), 0)
		if err != nil {
			t.Error(err)
		}
	}
	time.Sleep(time.Second)
	for i := 1; i < n; i += 2 {
		keyStr := fmt.Sprintf("key%v", i)
		cache.Get([]byte(keyStr))
	}

	for i := 1; i < n; i += 8 {
		keyStr := fmt.Sprintf("key%v", i)
		cache.Del([]byte(keyStr))
	}

	for i := 0; i < n; i += 2 {
		keyStr := fmt.Sprintf("key%v", i)
		valStr := strings.Repeat(keyStr, 10)
		err = cache.Set([]byte(keyStr), []byte(valStr), 0)
		if err != nil {
			t.Error(err)
		}
	}
	for i := 1; i < n; i += 2 {
		keyStr := fmt.Sprintf("key%v", i)
		expectedValStr := strings.Repeat(keyStr, 10)
		value, err = cache.Get([]byte(keyStr))
		if err == nil {
			if string(value) != expectedValStr {
				t.Errorf("value is %v, expected %v", string(value), expectedValStr)
			}
		}
		err = cache.GetFn([]byte(keyStr), func(val []byte) error {
			if string(val) != expectedValStr {
				t.Errorf("getfn: value is %v, expected %v", string(val), expectedValStr)
			}
			return nil
		})
	}

	t.Logf("hit rate is %v, evacuates %v, entries %v, average time %v, expire count %v\n",
		cache.HitRate(), cache.EvacuateCount(), cache.EntryCount(), cache.AverageAccessTime(), cache.ExpiredCount())

	cache.ResetStatistics()
	t.Logf("hit rate is %v, evacuates %v, entries %v, average time %v, expire count %v\n",
		cache.HitRate(), cache.EvacuateCount(), cache.EntryCount(), cache.AverageAccessTime(), cache.ExpiredCount())
}

func TestOverwrite(t *testing.T) {
	cache := NewCache(1024)
	key := []byte("abcd")
	var val []byte
	cache.Set(key, val, 0)
	val = []byte("efgh")
	cache.Set(key, val, 0)
	val = append(val, 'i')
	cache.Set(key, val, 0)
	if count := cache.OverwriteCount(); count != 0 {
		t.Error("overwrite count is", count, "expected ", 0)
	}
	res, _ := cache.Get(key)
	if string(res) != string(val) {
		t.Error(string(res))
	}
	val = append(val, 'j')
	cache.Set(key, val, 0)
	res, _ = cache.Get(key)
	if string(res) != string(val) {
		t.Error(string(res), "aaa")
	}
	val = append(val, 'k')
	cache.Set(key, val, 0)
	res, _ = cache.Get(key)
	if string(res) != "efghijk" {
		t.Error(string(res))
	}
	val = append(val, 'l')
	cache.Set(key, val, 0)
	res, _ = cache.Get(key)
	if string(res) != "efghijkl" {
		t.Error(string(res))
	}
	val = append(val, 'm')
	cache.Set(key, val, 0)
	if count := cache.OverwriteCount(); count != 3 {
		t.Error("overwrite count is", count, "expected ", 3)
	}
}

func TestGetOrSet(t *testing.T) {
	cache := NewCache(1024)
	key := []byte("abcd")
	val := []byte("efgh")

	r, err := cache.GetOrSet(key, val, 10)
	if err != nil || r != nil {
		t.Errorf("Expected to have nils: value=%v, err=%v", string(r), err)
	}

	// check entry
	r, err = cache.Get(key)
	if err != nil || string(r) != "efgh" {
		t.Errorf("Expected to have val=%v and err != nil, got: value=%v, err=%v", string(val), string(r), err)
	}

	// call twice for the same key
	val = []byte("xxxx")
	r, err = cache.GetOrSet(key, val, 10)
	if err != nil || string(r) != "efgh" {
		t.Errorf("Expected to get old record, got: value=%v, err=%v", string(r), err)
	}
	err = cache.GetFn(key, func(val []byte) error {
		if string(val) != "efgh" {
			t.Errorf("getfn: Expected to get old record, got: value=%v, err=%v", string(r), err)
		}
		return nil
	})
	if err != nil {
		t.Errorf("did not expect error from GetFn, got: %s", err)
	}
}

func TestViewCallbackPanicReleasesLock(t *testing.T) {
	for _, tc := range []struct {
		name string
		view func(*Cache, []byte, func([]byte) error) error
	}{
		{"GetFn", (*Cache).GetFn},
		{"PeekFn", (*Cache).PeekFn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cache := NewCache(minBufSize)
			key := []byte("key")
			value := []byte("value")
			if err := cache.Set(key, value, 0); err != nil {
				t.Fatal(err)
			}

			const panicValue = "callback panic"
			func() {
				defer func() {
					if got := recover(); got != panicValue {
						t.Errorf("expected callback panic %q, got %v", panicValue, got)
					}
				}()
				if err := tc.view(cache, key, func(got []byte) error {
					if !bytes.Equal(got, value) {
						t.Errorf("callback value = %q, want %q", got, value)
					}
					panic(panicValue)
				}); err != nil {
					t.Errorf("view: %v", err)
				}
			}()

			// Check the lock before exercising the API so a regression fails
			// immediately instead of hanging the test suite.
			lock := &cache.locks[hashFunc(key)&segmentAndOpVal]
			if !lock.TryLock() {
				t.Fatal("segment lock was not released after callback panic")
			}
			lock.Unlock()
			got, err := cache.Get(key)
			if err != nil || !bytes.Equal(got, value) {
				t.Fatalf("Get after callback panic: value = %q, err = %v", got, err)
			}
			cache.Clear()
			if _, err := cache.Get(key); err != ErrNotFound {
				t.Fatalf("Get after Clear: err = %v, want %v", err, ErrNotFound)
			}
		})
	}
}

func TestGetWithExpiration(t *testing.T) {
	cache := NewCache(1024)
	key := []byte("abcd")
	val := []byte("efgh")
	err := cache.Set(key, val, 2)
	if err != nil {
		t.Error("err should be nil", err.Error())
	}

	res, expiry, err := cache.GetWithExpiration(key)
	var expireTime time.Time
	startTime := time.Now()
	for {
		_, _, err := cache.GetWithExpiration(key)
		expireTime = time.Now()
		if err != nil {
			break
		}
		if time.Now().Unix() > int64(expiry+1) {
			break
		}
		time.Sleep(1 * time.Millisecond)
	}
	if time.Second > expireTime.Sub(startTime) || 3*time.Second < expireTime.Sub(startTime) {
		t.Error("Cache should expire within a second of the expire time")
	}

	if err != nil {
		t.Error("err should be nil", err.Error())
	}
	if !bytes.Equal(val, res) {
		t.Fatalf("%s should be the same as %s but isn't", res, val)
	}
}

func TestPeekWithExpiration(t *testing.T) {
	now := uint32(1000)
	key := []byte("abcd")
	val := []byte("efgh")

	t.Run("existing_key", func(t *testing.T) {
		expireSeconds := 60
		timer := new(mockTimer)
		timer.SetNowCallback(func() uint32 { return now })
		cache := NewCacheCustomTimer(1024, timer)
		if err := cache.Set(key, val, expireSeconds); err != nil {
			t.Fatalf("Set: err should be nil, got %v", err)
		}
		res, expiry, err := cache.PeekWithExpiration(key)
		if err != nil {
			t.Fatalf("err should be nil, got %v", err)
		}
		if res == nil {
			t.Fatal("value should not be nil")
		}
		if !bytes.Equal(val, res) {
			t.Fatalf("value got %q, want %q", res, val)
		}
		if want := now + uint32(expireSeconds); expiry != want {
			t.Errorf("expiry got %d, want %d", expiry, want)
		}
	})

	t.Run("expired_key", func(t *testing.T) {
		timer := new(mockTimer)
		timer.SetNowCallback(func() uint32 {
			switch timer.NowCallsCount() {
			case 1:
				return now // Set(expiredKey)
			case 2:
				return now + 100 // Get(expiredKey) sees expired
			default:
				return now
			}
		})
		cache := NewCacheCustomTimer(1024, timer)
		if err := cache.Set(key, val, 1); err != nil {
			t.Fatalf("Set expired key: err should be nil, got %v", err)
		}
		res, expiry, err := cache.PeekWithExpiration(key)
		if err != nil {
			t.Fatalf("PeekWithExpiration(expired): err should be nil (no expiry check), got %v", err)
		}
		if !bytes.Equal(res, val) {
			t.Fatalf("value got %q, want \"x\"", res)
		}
		if want := now + 1; expiry != want {
			t.Errorf("expiry got %d, want %d", expiry, want)
		}
		if _, err := cache.Get(key); err != ErrNotFound {
			t.Errorf("Get(expired): got %v, want ErrNotFound", err)
		}
		res, expiry, err = cache.PeekWithExpiration(key)
		if err != ErrNotFound || res != nil || expiry != 0 {
			t.Errorf("after eviction: got res=%v, expiry=%d, err=%v; want nil, 0, ErrNotFound", res, expiry, err)
		}
	})

	t.Run("missing_key", func(t *testing.T) {
		cache := NewCache(1024)
		res, expiry, err := cache.PeekWithExpiration([]byte("missing"))
		if err != ErrNotFound {
			t.Errorf("err got %v, want ErrNotFound", err)
		}
		if res != nil {
			t.Errorf("value got %v, want nil", res)
		}
		if expiry != 0 {
			t.Errorf("expiry got %d, want 0", expiry)
		}
	})
}

func TestMultiGet(t *testing.T) {
	cache := NewCache(1024)
	cache.Set([]byte("k1"), []byte("v1"), 0)
	cache.Set([]byte("k2"), []byte("v2"), 0)
	cache.Set([]byte("k3"), []byte("v3"), 0)

	keys := [][]byte{[]byte("k1"), []byte("k2"), []byte("missing"), []byte("k3")}
	values, errs := cache.MultiGet(keys)
	if len(values) != len(keys) || len(errs) != len(keys) {
		t.Fatalf("len(values)=%d, len(errs)=%d, want %d", len(values), len(errs), len(keys))
	}
	if errs[0] != nil || !bytes.Equal(values[0], []byte("v1")) {
		t.Errorf("keys[0]: value=%q, err=%v", values[0], errs[0])
	}
	if errs[1] != nil || !bytes.Equal(values[1], []byte("v2")) {
		t.Errorf("keys[1]: value=%q, err=%v", values[1], errs[1])
	}
	if errs[2] != ErrNotFound || values[2] != nil {
		t.Errorf("keys[2] (missing): value=%v, err=%v", values[2], errs[2])
	}
	if errs[3] != nil || !bytes.Equal(values[3], []byte("v3")) {
		t.Errorf("keys[3]: value=%q, err=%v", values[3], errs[3])
	}

	// Empty keys
	values, errs = cache.MultiGet(nil)
	if values != nil || errs != nil {
		t.Errorf("MultiGet(nil): got values=%v, errs=%v", values, errs)
	}
	values, errs = cache.MultiGet([][]byte{})
	if values != nil || errs != nil {
		t.Errorf("MultiGet(empty): got values=%v, errs=%v", values, errs)
	}
}

func TestGetWithExpirationAndBuf(t *testing.T) {
	cache := NewCache(1024)
	key := []byte("abcd")
	val := []byte("efgh")
	err := cache.Set(key, val, 2)
	if err != nil {
		t.Error("err should be nil", err.Error())
	}

	buf := make([]byte, 0, len(val))
	res, expiry, err := cache.GetWithExpirationAndBuf(key, buf)
	var expireTime time.Time
	startTime := time.Now()
	for {
		_, _, err := cache.GetWithExpirationAndBuf(key, buf)
		expireTime = time.Now()
		if err != nil {
			break
		}
		if time.Now().Unix() > int64(expiry+1) {
			break
		}
		time.Sleep(1 * time.Millisecond)
	}
	if time.Second > expireTime.Sub(startTime) || 3*time.Second < expireTime.Sub(startTime) {
		t.Error("Cache should expire within a second of the expire time")
	}

	if err != nil {
		t.Error("err should be nil", err.Error())
	}
	if !bytes.Equal(val, res) {
		t.Fatalf("%s should be the same as %s but isn't", res, val)
	}
}

func TestExpire(t *testing.T) {
	cache := NewCache(1024)
	key := []byte("abcd")
	val := []byte("efgh")
	err := cache.Set(key, val, 1)
	if err != nil {
		t.Error("err should be nil")
	}
	time.Sleep(time.Second)
	val, err = cache.Get(key)
	if err == nil {
		t.Fatal("key should be expired", string(val))
	}

	cache.ResetStatistics()
	if cache.ExpiredCount() != 0 {
		t.Error("expired count should be zero.")
	}
}

func TestDelExpired(t *testing.T) {
	now := uint32(1_700_000_000)
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 { return now })
	cache := NewCacheCustomTimer(1024, timer)
	val := []byte("efgh")
	if err := cache.Set([]byte("expired"), val, 1); err != nil {
		t.Fatal(err)
	}
	if err := cache.Set([]byte("live"), val, 60); err != nil {
		t.Fatal(err)
	}
	if err := cache.Set([]byte("noexpire"), val, 0); err != nil {
		t.Fatal(err)
	}
	now++

	if cache.Del([]byte("expired")) {
		t.Error("del should not return affected true for an expired key")
	}
	if got := cache.ExpiredCount(); got != 1 {
		t.Errorf("expired count = %d, want 1", got)
	}
	if !cache.Del([]byte("live")) {
		t.Error("del should return affected true for a key that has not expired")
	}
	if !cache.Del([]byte("noexpire")) {
		t.Error("del should return affected true for a key without expiration")
	}
	if got := cache.ExpiredCount(); got != 1 {
		t.Errorf("expired count after deleting live keys = %d, want 1", got)
	}
	if got := cache.EntryCount(); got != 0 {
		t.Errorf("entry count = %d, want 0", got)
	}
}

func TestTTLExpiredReapsEntry(t *testing.T) {
	now := uint32(1_700_000_000)
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 { return now })
	cache := NewCacheCustomTimer(1024, timer)
	val := []byte("efgh")
	if err := cache.Set([]byte("expired"), val, 1); err != nil {
		t.Fatal(err)
	}
	if err := cache.Set([]byte("live"), val, 60); err != nil {
		t.Fatal(err)
	}
	now++

	if _, err := cache.TTL([]byte("expired")); !errors.Is(err, ErrNotFound) {
		t.Errorf("ttl err = %v, want ErrNotFound", err)
	}
	if got := cache.ExpiredCount(); got != 1 {
		t.Errorf("expired count = %d, want 1", got)
	}
	if got := cache.EntryCount(); got != 1 {
		t.Errorf("entry count = %d, want 1 (only the live entry)", got)
	}
	// A second TTL call must not count the same expiration again.
	if _, err := cache.TTL([]byte("expired")); !errors.Is(err, ErrNotFound) {
		t.Errorf("second ttl err = %v, want ErrNotFound", err)
	}
	if got := cache.ExpiredCount(); got != 1 {
		t.Errorf("expired count after second ttl = %d, want 1", got)
	}
	if ttl, err := cache.TTL([]byte("live")); err != nil || ttl != 59 {
		t.Errorf("live ttl = %d, %v; want 59, nil", ttl, err)
	}
}

func TestTTL(t *testing.T) {
	t.Run("with no expire key", testTTLWithNoExpireKey)
	t.Run("with expire key, not yet expired", testTTLWithNotYetExpiredKey)
	t.Run("with expire key, expired", testTTLWithExpiredKey)
	t.Run("with not found key", testTTLWithNotFoundKey)
}

func testTTLWithNoExpireKey(t *testing.T) {
	t.Parallel()

	// arrange
	var now uint32 = 1659954367
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 {
		return now
	})
	cache := NewCacheCustomTimer(512*1024, timer)
	key := []byte("test-key")
	value := []byte("this key does not expire")
	expireSeconds := 0
	if err := cache.Set(key, value, expireSeconds); err != nil {
		t.Fatalf("prerequisite failed: could not set the key to query ttl for: %v", err)
	}

	// act
	ttl, err := cache.TTL(key)
	// assert
	if err != nil {
		t.Errorf("expected nil, but got %v", err)
	}
	if ttl != uint32(expireSeconds) {
		t.Errorf("expected %d, but got %d ", expireSeconds, ttl)
	}
	if timer.NowCallsCount() != 1 {
		t.Errorf("expected %d, but got %d ", 1, timer.NowCallsCount())
	}
}

func testTTLWithNotYetExpiredKey(t *testing.T) {
	t.Parallel()

	// arrange
	var now uint32 = 1659954368
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 {
		return now
	})
	cache := NewCacheCustomTimer(512*1024, timer)
	key := []byte("test-key")
	value := []byte("this key expires, but is not expired")
	expireSeconds := 300
	if err := cache.Set(key, value, expireSeconds); err != nil {
		t.Fatalf("prerequisite failed: could not set the key to query ttl for: %v", err)
	}

	// act
	ttl, err := cache.TTL(key)
	// assert
	if err != nil {
		t.Errorf("expected nil, but got %v", err)
	}
	if ttl != uint32(expireSeconds) {
		t.Errorf("expected %d, but got %d ", expireSeconds, ttl)
	}
	if timer.NowCallsCount() != 2 { // one call from set, one from ttl
		t.Errorf("expected %d, but got %d ", 2, timer.NowCallsCount())
	}
}

func testTTLWithExpiredKey(t *testing.T) {
	t.Parallel()

	// arrange
	var now uint32 = 1659954369
	expireSeconds := 600
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 {
		switch timer.NowCallsCount() {
		case 1:
			return now
		case 2:
			return now + uint32(expireSeconds)
		}

		return now
	})
	cache := NewCacheCustomTimer(512*1024, timer)
	key := []byte("test-key")
	value := []byte("this key is expired")
	if err := cache.Set(key, value, expireSeconds); err != nil {
		t.Fatalf("prerequisite failed: could not set the key to query ttl for: %v", err)
	}

	// act
	ttl, err := cache.TTL(key)

	// assert
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected %v, but got %v", ErrNotFound, err)
	}
	if ttl != 0 {
		t.Errorf("expected %d, but got %d ", 0, ttl)
	}
	if timer.NowCallsCount() != 2 { // one call from set, one from ttl
		t.Errorf("expected %d, but got %d ", 2, timer.NowCallsCount())
	}
}

func testTTLWithNotFoundKey(t *testing.T) {
	t.Parallel()

	// arrange
	timer := new(mockTimer)
	cache := NewCacheCustomTimer(512*1024, timer)
	key := []byte("test-not-found-key")

	// act
	ttl, err := cache.TTL(key)

	// assert
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected %v, but got %v", ErrNotFound, err)
	}
	if ttl != 0 {
		t.Errorf("expected %d, but got %d ", 0, ttl)
	}
	if timer.NowCallsCount() != 0 {
		t.Errorf("expected %d, but got %d ", 0, timer.NowCallsCount())
	}
}

func TestTouch(t *testing.T) {
	cache := NewCache(1024)
	key1 := []byte("abcd")
	val1 := []byte("efgh")
	key2 := []byte("ijkl")
	val2 := []byte("mnop")
	err := cache.Set(key1, val1, 1)
	if err != nil {
		t.Error("err should be nil", err.Error())
	}
	err = cache.Set(key2, val2, 1)
	if err != nil {
		t.Error("err should be nil", err.Error())
	}
	if touched := cache.TouchedCount(); touched != 0 {
		t.Fatalf("touched count should be 0, but %d returned", touched)
	}
	err = cache.Touch(key1, 2)
	if err != nil {
		t.Error("err should be nil", err.Error())
	}
	time.Sleep(time.Second)
	ttl, err := cache.TTL(key1)
	if err != nil {
		t.Error("err should be nil", err.Error())
	}
	if ttl != 1 {
		t.Fatalf("ttl should be 1, but %d returned", ttl)
	}
	if touched := cache.TouchedCount(); touched != 1 {
		t.Fatalf("touched count should be 1, but %d returned", touched)
	}
	err = cache.Touch(key2, 2)
	if err != ErrNotFound {
		t.Error("error should be ErrNotFound after expiring")
	}
	if touched := cache.TouchedCount(); touched != 1 {
		t.Fatalf("touched count should be 1, but %d returned", touched)
	}
}

func TestTouchedCountReset(t *testing.T) {
	cache := NewCache(1024)
	key1 := []byte("key1")
	key2 := []byte("key2")
	val := []byte("val")

	if err := cache.Set(key1, val, 60); err != nil {
		t.Fatalf("Set key1: %v", err)
	}
	if err := cache.Set(key2, val, 60); err != nil {
		t.Fatalf("Set key2: %v", err)
	}
	if err := cache.Touch(key1, 120); err != nil {
		t.Fatalf("Touch key1: %v", err)
	}
	if err := cache.Touch(key2, 120); err != nil {
		t.Fatalf("Touch key2: %v", err)
	}
	if got := cache.TouchedCount(); got != 2 {
		t.Fatalf("touched count = %d, want 2", got)
	}

	cache.ResetStatistics()
	if got := cache.TouchedCount(); got != 0 {
		t.Fatalf("touched count after ResetStatistics = %d, want 0", got)
	}

	if err := cache.Touch(key1, 180); err != nil {
		t.Fatalf("Touch key1 after ResetStatistics: %v", err)
	}
	if got := cache.TouchedCount(); got != 1 {
		t.Fatalf("touched count after re-touch = %d, want 1", got)
	}

	cache.Clear()
	if got := cache.TouchedCount(); got != 0 {
		t.Fatalf("touched count after Clear = %d, want 0", got)
	}
}

func TestAverageAccessTimeWhenUpdateInplace(t *testing.T) {
	cache := NewCache(1024)

	key := []byte("test-key")
	valueLong := []byte("very-long-de-value")
	valueShort := []byte("short")

	err := cache.Set(key, valueLong, 0)
	if err != nil {
		t.Fatal("err should be nil")
	}
	now := time.Now().Unix()
	aat := cache.AverageAccessTime()
	if (now - aat) > 1 {
		t.Fatalf("track average access time error, now:%d, aat:%d", now, aat)
	}

	time.Sleep(time.Second * 4)
	err = cache.Set(key, valueShort, 0)
	if err != nil {
		t.Fatal("err should be nil")
	}
	now = time.Now().Unix()
	aat = cache.AverageAccessTime()
	if (now - aat) > 1 {
		t.Fatalf("track average access time error, now:%d, aat:%d", now, aat)
	}
}

func TestAverageAccessTimeWhenUpdateWithNewSpace(t *testing.T) {
	cache := NewCache(1024)

	key := []byte("test-key")
	valueLong := []byte("very-long-de-value")
	valueShort := []byte("short")

	err := cache.Set(key, valueShort, 0)
	if err != nil {
		t.Fatal("err should be nil")
	}
	now := time.Now().Unix()
	aat := cache.AverageAccessTime()
	if (now - aat) > 1 {
		t.Fatalf("track average access time error, now:%d, aat:%d", now, aat)
	}

	time.Sleep(time.Second * 4)
	err = cache.Set(key, valueLong, 0)
	if err != nil {
		t.Fatal("err should be nil")
	}
	now = time.Now().Unix()
	aat = cache.AverageAccessTime()
	if (now - aat) > 2 {
		t.Fatalf("track average access time error, now:%d, aat:%d", now, aat)
	}
}

func TestAverageAccessTimeWithClockRollback(t *testing.T) {
	for _, tc := range []struct {
		name string
		read func(*Cache, []byte) ([]byte, error)
	}{
		{"Get", (*Cache).Get},
		{"GetFn", func(cache *Cache, key []byte) (value []byte, err error) {
			err = cache.GetFn(key, func(got []byte) error {
				value = append([]byte(nil), got...)
				return nil
			})
			return
		}},
		{"MultiGet", func(cache *Cache, key []byte) ([]byte, error) {
			values, errs := cache.MultiGet([][]byte{key, key})
			if errs[1] != nil {
				return nil, errs[1]
			}
			return values[0], errs[0]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			now := uint32(100)
			timer := new(mockTimer)
			timer.SetNowCallback(func() uint32 { return now })
			cache := NewCacheCustomTimer(minBufSize, timer)
			key := []byte("key")
			value := []byte("value")
			if err := cache.Set(key, value, 60); err != nil {
				t.Fatal(err)
			}
			for _, timestamp := range []uint32{101, 99, 99, 102} {
				now = timestamp
				got, err := tc.read(cache, key)
				if err != nil || !bytes.Equal(got, value) {
					t.Fatalf("read at %d: value = %q, err = %v", now, got, err)
				}
				if got := cache.AverageAccessTime(); got != int64(now) {
					t.Fatalf("AverageAccessTime = %d, want %d", got, now)
				}
				ttl, err := cache.TTL(key)
				if err != nil || ttl != 160-now {
					t.Fatalf("TTL at %d: ttl = %d, err = %v, want %d", now, ttl, err, 160-now)
				}
			}
		})
	}
}

func TestLargeEntry(t *testing.T) {
	cacheSize := 512 * 1024
	cache := NewCache(cacheSize)
	key := make([]byte, 65536)
	val := []byte("efgh")
	err := cache.Set(key, val, 0)
	if err != ErrLargeKey {
		t.Error("large key should return ErrLargeKey")
	}
	val, err = cache.Get(key)
	if val != nil {
		t.Error("value should be nil when get a big key")
	}
	key = []byte("abcd")
	maxValLen := cacheSize/1024 - ENTRY_HDR_SIZE - len(key)
	val = make([]byte, maxValLen+1)
	err = cache.Set(key, val, 0)
	if err != ErrLargeEntry {
		t.Error("err should be ErrLargeEntry", err)
	}
	val = make([]byte, maxValLen-2)
	err = cache.Set(key, val, 0)
	if err != nil {
		t.Error(err)
	}
	val = append(val, 0)
	err = cache.Set(key, val, 0)
	if err != nil {
		t.Error(err)
	}
	val = append(val, 0)
	err = cache.Set(key, val, 0)
	if err != nil {
		t.Error(err)
	}
	if cache.OverwriteCount() != 1 {
		t.Errorf("over write count should be one, actual: %d.", cache.OverwriteCount())
	}
	val = append(val, 0)
	err = cache.Set(key, val, 0)
	if err != ErrLargeEntry {
		t.Error("err should be ErrLargeEntry", err)
	}

	cache.ResetStatistics()
	if cache.OverwriteCount() != 0 {
		t.Error("over write count should be zero.")
	}
}

func TestInt64Key(t *testing.T) {
	cache := NewCache(1024)
	err := cache.SetInt(1, []byte("abc"), 3)
	if err != nil {
		t.Error("err should be nil")
	}
	err = cache.SetInt(2, []byte("cde"), 3)
	if err != nil {
		t.Error("err should be nil")
	}
	val, err := cache.GetInt(1)
	if err != nil {
		t.Error("err should be nil")
	}
	if !bytes.Equal(val, []byte("abc")) {
		t.Error("value not equal")
	}
	time.Sleep(2 * time.Second)
	val, expiry, err := cache.GetIntWithExpiration(1)
	if err != nil {
		t.Error("err should be nil")
	}
	if !bytes.Equal(val, []byte("abc")) {
		t.Error("value not equal")
	}
	now := time.Now()
	if expiry != uint32(now.Unix()+1) {
		t.Errorf("Expiry should one second in the future but was %v", now)
	}

	affected := cache.DelInt(1)
	if !affected {
		t.Error("del should return affected true")
	}
	_, err = cache.GetInt(1)
	if err != ErrNotFound {
		t.Error("error should be ErrNotFound after being deleted")
	}
}

func TestIterator(t *testing.T) {
	cache := NewCache(1024)
	count := 10000
	for i := 0; i < count; i++ {
		err := cache.Set([]byte(fmt.Sprintf("%d", i)), []byte(fmt.Sprintf("val%d", i)), 0)
		if err != nil {
			t.Error(err)
		}
	}
	// Set some value that expires to make sure expired entry is not returned.
	cache.Set([]byte("abc"), []byte("def"), 1)
	time.Sleep(2 * time.Second)
	it := cache.NewIterator()
	for i := 0; i < count; i++ {
		entry := it.Next()
		if entry == nil {
			t.Fatalf("entry is nil for %d", i)
		}
		if string(entry.Value) != "val"+string(entry.Key) {
			t.Fatalf("entry key value not match %s %s", entry.Key, entry.Value)
		}
	}
	e := it.Next()
	if e != nil {
		t.Fail()
	}
}

func TestIteratorExpireAt(t *testing.T) {
	cache := NewCache(1024)
	expireSecond := uint32(5)
	// Set some value that expires to make sure expired entry is not returned.
	cache.Set([]byte("no_expire"), []byte("def"), 0)
	cache.Set([]byte("has_expire"), []byte("exp"), int(expireSecond))

	it := cache.NewIterator()
	for {
		next := it.Next()
		if next == nil {
			break
		}
		if string(next.Key) == "no_expire" && next.ExpireAt != 0 {
			t.Fatalf("no_expire's ExpireAt should be 0")
		}
		expectExpireAt := uint32(time.Now().Unix()) + expireSecond
		if string(next.Key) == "has_expire" && next.ExpireAt != expectExpireAt {
			t.Fatalf("has_expire's ExpireAt should be 10,actually is %d", next.ExpireAt)
		}
	}
	time.Sleep(time.Duration(expireSecond) * time.Second)
	it2 := cache.NewIterator()
	for {
		next := it2.Next()
		if next == nil {
			return
		}
		if string(next.Key) == "no_expire" && next.ExpireAt != 0 {
			t.Fatalf("no_expire's ExpireAt should be 0")
		}
		if string(next.Key) == "has_expire" {
			t.Fatalf("has_expire should expired")
		}
	}
}

// sameSlotKeys returns n keys that hash to the same segment and the same slot.
func sameSlotKeys(t *testing.T, n int) [][]byte {
	t.Helper()
	groups := make(map[uint32][][]byte)
	for i := 0; i < 1<<22; i++ {
		key := []byte(fmt.Sprintf("slot-key-%d", i))
		h := hashFunc(key)
		id := uint32(h&segmentAndOpVal)<<8 | uint32(uint8(h>>8))
		groups[id] = append(groups[id], key)
		if len(groups[id]) == n {
			return groups[id]
		}
	}
	t.Fatalf("could not find %d keys that share a segment and a slot", n)
	return nil
}

func TestIteratorDelReturnedEntryDoesNotSkipNext(t *testing.T) {
	cache := NewCache(minBufSize)
	keys := sameSlotKeys(t, 2)
	for i, key := range keys {
		if err := cache.Set(key, []byte(strconv.Itoa(i)), 0); err != nil {
			t.Fatal(err)
		}
	}

	it := cache.NewIterator()
	first := it.Next()
	if first == nil {
		t.Fatal("expected a first entry")
	}
	if !cache.Del(first.Key) {
		t.Fatalf("Del(%q) did not delete the entry", first.Key)
	}

	second := it.Next()
	if second == nil {
		t.Fatalf("iterator skipped the remaining entry; EntryCount = %d", cache.EntryCount())
	}
	if bytes.Equal(second.Key, first.Key) {
		t.Fatalf("iterator returned %q twice", first.Key)
	}
	if extra := it.Next(); extra != nil {
		t.Fatalf("unexpected extra entry %q", extra.Key)
	}
}

func TestIteratorDelEveryReturnedEntry(t *testing.T) {
	cache := NewCache(minBufSize)
	keys := sameSlotKeys(t, 4)
	for _, key := range keys {
		if err := cache.Set(key, key, 0); err != nil {
			t.Fatal(err)
		}
	}

	seen := make(map[string]int)
	it := cache.NewIterator()
	for e := it.Next(); e != nil; e = it.Next() {
		seen[string(e.Key)]++
		if !cache.Del(e.Key) {
			t.Fatalf("Del(%q) did not delete the entry", e.Key)
		}
	}
	for _, key := range keys {
		if seen[string(key)] != 1 {
			t.Fatalf("key %q was returned %d times, want 1", key, seen[string(key)])
		}
	}
	if got := cache.EntryCount(); got != 0 {
		t.Fatalf("EntryCount = %d, want 0", got)
	}
}

func TestSetLargerEntryDeletesWrongEntry(t *testing.T) {
	cachesize := 512 * 1024
	cache := NewCache(cachesize)

	value1 := "aaa"
	key1 := []byte("key1")
	value := value1
	cache.Set(key1, []byte(value), 0)

	it := cache.NewIterator()
	entry := it.Next()
	if !bytes.Equal(entry.Key, key1) {
		t.Fatalf("key %s not equal to %s", entry.Key, key1)
	}
	if !bytes.Equal(entry.Value, []byte(value)) {
		t.Fatalf("value %s not equal to %s", entry.Value, value)
	}
	entry = it.Next()
	if entry != nil {
		t.Fatalf("expected nil entry but got %s %s", entry.Key, entry.Value)
	}

	value = value1 + "XXXXXX"
	cache.Set(key1, []byte(value), 0)

	value = value1 + "XXXXYYYYYYY"
	cache.Set(key1, []byte(value), 0)
	it = cache.NewIterator()
	entry = it.Next()
	if !bytes.Equal(entry.Key, key1) {
		t.Fatalf("key %s not equal to %s", entry.Key, key1)
	}
	if !bytes.Equal(entry.Value, []byte(value)) {
		t.Fatalf("value %s not equal to %s", entry.Value, value)
	}
	entry = it.Next()
	if entry != nil {
		t.Fatalf("expected nil entry but got %s %s", entry.Key, entry.Value)
	}
}

func TestRace(t *testing.T) {
	cache := NewCache(minBufSize)
	inUse := 8
	wg := sync.WaitGroup{}
	var iters int64 = 1000

	wg.Add(6)
	addFunc := func() {
		var i int64
		for i = 0; i < iters; i++ {
			err := cache.SetInt(int64(mrand.Intn(inUse)), []byte("abc"), 1)
			if err != nil {
				t.Errorf("err: %s", err)
			}
		}
		wg.Done()
	}
	getFunc := func() {
		var i int64
		for i = 0; i < iters; i++ {
			_, _ = cache.GetInt(int64(mrand.Intn(inUse))) // it will likely error w/ delFunc running too
		}
		wg.Done()
	}
	delFunc := func() {
		var i int64
		for i = 0; i < iters; i++ {
			cache.DelInt(int64(mrand.Intn(inUse)))
		}
		wg.Done()
	}
	evacFunc := func() {
		var i int64
		for i = 0; i < iters; i++ {
			_ = cache.EvacuateCount()
			_ = cache.ExpiredCount()
			_ = cache.EntryCount()
			_ = cache.AverageAccessTime()
			_ = cache.HitCount()
			_ = cache.LookupCount()
			_ = cache.HitRate()
			_ = cache.OverwriteCount()
		}
		wg.Done()
	}
	resetFunc := func() {
		var i int64
		for i = 0; i < iters; i++ {
			cache.ResetStatistics()
		}
		wg.Done()
	}
	clearFunc := func() {
		var i int64
		for i = 0; i < iters; i++ {
			cache.Clear()
		}
		wg.Done()
	}

	go addFunc()
	go getFunc()
	go delFunc()
	go evacFunc()
	go resetFunc()
	go clearFunc()
	wg.Wait()
}

func TestConcurrentSet(t *testing.T) {
	var wg sync.WaitGroup
	cache := NewCache(256 * 1024 * 1024)
	N := 4000
	routines := 50
	wg.Add(routines)
	for k := 0; k < routines; k++ {
		go func(fact int) {
			defer wg.Done()
			for i := N * fact; i < (fact+1)*N; i++ {
				var key, value [8]byte

				binary.LittleEndian.PutUint64(key[:], uint64(i))
				binary.LittleEndian.PutUint64(value[:], uint64(i*2))
				cache.Set(key[:], value[:], 0)
			}
		}(k)
	}
	wg.Wait()
	for i := 0; i < routines*N; i++ {
		var key, value [8]byte

		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.GetWithBuf(key[:], value[:])
		var num uint64
		binary.Read(bytes.NewBuffer(value[:]), binary.LittleEndian, &num)
		if num != uint64(i*2) {
			t.Fatalf("key %d not equal to %d", int(num), (i * 2))
		}
	}
}

func TestEvacuateCount(t *testing.T) {
	cache := NewCache(1024 * 1024)
	n := 100000
	for i := 0; i < n; i++ {
		err := cache.Set([]byte(strconv.Itoa(i)), []byte("A"), 0)
		if err != nil {
			log.Fatal(err)
		}
	}
	missingItems := 0
	for i := 0; i < n; i++ {
		res, err := cache.Get([]byte(strconv.Itoa(i)))
		if err == ErrNotFound || (err == nil && string(res) != "A") {
			missingItems++
		} else if err != nil {
			log.Fatal(err)
		}
	}
	if cache.EntryCount()+cache.EvacuateCount() != int64(n) {
		t.Fatal(cache.EvacuateCount(), cache.EvacuateCount())
	}
}

func BenchmarkCacheSet(b *testing.B) {
	cache := NewCache(256 * 1024 * 1024)
	var key [8]byte
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], make([]byte, 8), 0)
	}
}

func BenchmarkParallelCacheSet(b *testing.B) {
	cache := NewCache(256 * 1024 * 1024)
	var key [8]byte

	b.RunParallel(func(pb *testing.PB) {
		counter := 0
		b.ReportAllocs()

		for pb.Next() {
			binary.LittleEndian.PutUint64(key[:], uint64(counter))
			cache.Set(key[:], make([]byte, 8), 0)
			counter = counter + 1
		}
	})
}

func BenchmarkMapSet(b *testing.B) {
	m := make(map[string][]byte)
	var key [8]byte
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		m[string(key[:])] = make([]byte, 8)
	}
}

func BenchmarkCacheGet(b *testing.B) {
	b.ReportAllocs()
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	var key [8]byte
	buf := make([]byte, 64)
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], buf, 0)
	}
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Get(key[:])
	}
}

func BenchmarkCacheGetFn(b *testing.B) {
	b.ReportAllocs()
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	var key [8]byte
	buf := make([]byte, 64)
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], buf, 0)
	}
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		_ = cache.GetFn(key[:], func(val []byte) error {
			_ = val
			return nil
		})
	}
	b.Logf("b.N: %d; hit rate: %f", b.N, cache.HitRate())
}

func BenchmarkParallelCacheGet(b *testing.B) {
	b.ReportAllocs()
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	buf := make([]byte, 64)
	var key [8]byte
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], buf, 0)
	}
	b.StartTimer()
	b.RunParallel(func(pb *testing.PB) {
		counter := 0
		b.ReportAllocs()
		for pb.Next() {
			binary.LittleEndian.PutUint64(key[:], uint64(counter))
			cache.Get(key[:])
			counter = counter + 1
		}
	})
}

func BenchmarkCacheGetWithBuf(b *testing.B) {
	b.ReportAllocs()
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	var key [8]byte
	buf := make([]byte, 64)
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], buf, 0)
	}
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.GetWithBuf(key[:], buf)
	}
}

func BenchmarkParallelCacheGetWithBuf(b *testing.B) {
	b.ReportAllocs()
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	var key [8]byte
	buf := make([]byte, 64)
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], buf, 0)
	}
	b.StartTimer()

	b.RunParallel(func(pb *testing.PB) {
		counter := 0
		b.ReportAllocs()
		for pb.Next() {
			binary.LittleEndian.PutUint64(key[:], uint64(counter))
			cache.GetWithBuf(key[:], buf)
			counter = counter + 1
		}
	})
}

func BenchmarkCacheGetWithExpiration(b *testing.B) {
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	var key [8]byte
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], make([]byte, 8), 0)
	}
	b.StartTimer()
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.GetWithExpiration(key[:])
	}
}

const (
	benchDataSize  = 100_00
	benchBatchSize = 100
)

func BenchmarkParallelCacheGetBatched(b *testing.B) {
	b.ReportAllocs()
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	buf := make([]byte, 64)
	var key [8]byte
	for i := 0; i < benchDataSize; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], buf, 0)
	}
	b.StartTimer()
	b.RunParallel(func(pb *testing.PB) {
		keys := make([][]byte, benchBatchSize)
		for i := range keys {
			keys[i] = make([]byte, 8)
		}
		i := 0
		for pb.Next() {
			for j := 0; j < benchBatchSize; j++ {
				binary.LittleEndian.PutUint64(key[:], uint64((i+j)%benchDataSize))
				cache.Get(key[:])
			}
			i++
		}
	})
}

func BenchmarkParallelCacheMultiGetBatched(b *testing.B) {
	b.ReportAllocs()
	b.StopTimer()
	cache := NewCache(256 * 1024 * 1024)
	buf := make([]byte, 64)
	var key [8]byte
	for i := 0; i < benchDataSize; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		cache.Set(key[:], buf, 0)
	}
	b.StartTimer()
	b.RunParallel(func(pb *testing.PB) {
		keys := make([][]byte, benchBatchSize)
		for i := range keys {
			keys[i] = make([]byte, 8)
		}
		i := 0
		for pb.Next() {
			for j := 0; j < benchBatchSize; j++ {
				binary.LittleEndian.PutUint64(keys[j], uint64((i+j)%benchDataSize))
			}
			cache.MultiGet(keys)
			i++
		}
	})
}

func BenchmarkMapGet(b *testing.B) {
	b.StopTimer()
	m := make(map[string][]byte)
	var key [8]byte
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		m[string(key[:])] = make([]byte, 8)
	}
	b.StartTimer()
	var hitCount int64
	for i := 0; i < b.N; i++ {
		binary.LittleEndian.PutUint64(key[:], uint64(i))
		if m[string(key[:])] != nil {
			hitCount++
		}
	}
}

func BenchmarkHashFunc(b *testing.B) {
	key := make([]byte, 8)
	rand.Read(key)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		hashFunc(key)
	}
}

func benchmarkTTL(expireSeconds int) func(b *testing.B) {
	return func(b *testing.B) {
		cache := NewCache(512 * 1024)
		key := []byte("bench-ttl-key")
		value := []byte("bench-ttl-value")
		if err := cache.Set(key, value, expireSeconds); err != nil {
			b.Fatalf("prerequisite failed: could not set the key to query TTL for: %v", err)
		}

		b.ReportAllocs()
		b.ResetTimer()

		for i := 0; i < b.N; i++ {
			_, err := cache.TTL(key)
			if err != nil {
				b.Error(err)
			}
		}
	}
}

func BenchmarkTTL_withKeyThatDoesNotExpire(b *testing.B) {
	benchmarkTTL(0)(b)
}

func BenchmarkTTL_withKeyThatDoesExpire(b *testing.B) {
	benchmarkTTL(30)(b)
}

func TestConcurrentGetTTL(t *testing.T) {
	cache := NewCache(256 * 1024 * 1024)
	primaryKey := []byte("hello")
	primaryVal := []byte("world")
	cache.Set(primaryKey, primaryVal, 2)

	// Do concurrent mutation by adding various keys.
	for i := 0; i < 1000; i++ {
		go func(idx int) {
			keyValue := []byte(fmt.Sprintf("counter_%d", idx))
			cache.Set(keyValue, keyValue, 0)
		}(i)
	}

	// While trying to read the TTL.
	_, err := cache.TTL(primaryKey)
	if err != nil {
		t.Fatalf("Failed to get the TTL with an error: %+v", err)
	}
}

func TestSetAndGet(t *testing.T) {
	cache := NewCache(1024)
	key := []byte("abcd")
	val1 := []byte("efgh")

	_, found, _ := cache.SetAndGet(key, val1, 0)
	if found == true {
		t.Fatalf("SetAndGet unexpected found data")
	}

	val2 := []byte("ijkl")
	rval, found, _ := cache.SetAndGet(key, val2, 0)
	if found == false {
		t.Fatalf("SetAndGet expected found data")
	}
	if string(val1) != string(rval) {
		t.Fatalf("SetAndGet expected SetAndGet %s: got %s", string(val1), string(rval))
	}
}

func TestUpdate(t *testing.T) {
	testName := "Update"
	cache := NewCache(1024)
	key := []byte("abcd")
	val1 := []byte("efgh")
	val2 := []byte("ijkl")

	var found, replaced bool
	var err error
	var prevVal, updaterVal []byte
	updaterReplace := false
	expireSeconds := 123

	updater := func(value []byte, found bool) ([]byte, bool, int) {
		prevVal = value
		return updaterVal, updaterReplace, expireSeconds
	}

	setUpdaterResponse := func(value []byte, replace bool) {
		updaterVal = value
		updaterReplace = replace
	}

	assertExpectations := func(testCase int, expectedFound, expectedReplaced bool, expectedPrevVal []byte,
		expectedVal []byte,
	) {
		failPrefix := fmt.Sprintf("%s(%d)", testName, testCase)

		if expectedFound != found {
			t.Fatalf("%s found should be %v", failPrefix, expectedFound)
		}
		if expectedReplaced != replaced {
			t.Fatalf("%s found should be %v", failPrefix, expectedReplaced)
		}
		if err != nil {
			t.Fatalf("%s unexpected err %v", failPrefix, err)
		}
		if string(prevVal) != string(expectedPrevVal) {
			t.Fatalf("%s previous value expected %s instead of %s", failPrefix, string(expectedPrevVal),
				string(prevVal))
		}

		// Check value
		value, err := cache.Get(key)
		if err == ErrNotFound && expectedVal != nil {
			t.Fatalf("%s previous value expected %s instead of nil", failPrefix, string(expectedVal))
		}
		if string(value) != string(expectedVal) {
			t.Fatalf("%s previous value expected %s instead of %s", failPrefix, string(expectedVal), string(value))
		}
	}

	// Doesn't exist yet, decide not to update, set should not be called
	found, replaced, err = cache.Update(key, updater)
	assertExpectations(1, false, false, nil, nil)

	// Doesn't exist yet, decide to update, set should be called with new value
	setUpdaterResponse(val1, true)
	found, replaced, err = cache.Update(key, updater)
	assertExpectations(2, false, true, nil, val1)

	// Key exists, decide to update, updater is given old value and set should be called with new value
	setUpdaterResponse(val2, true)
	found, replaced, err = cache.Update(key, updater)
	assertExpectations(3, true, true, val1, val2)

	// Key exists, decide not to update, updater is given old value and set should not be called
	setUpdaterResponse(val1, false)
	found, replaced, err = cache.Update(key, updater)
	assertExpectations(4, true, false, val2, val2)
}

func TestUpdateSetError(t *testing.T) {
	cache := NewCache(minBufSize)
	key, original := []byte("key"), []byte("original")
	if err := cache.Set(key, original, 0); err != nil {
		t.Fatal(err)
	}

	large := make([]byte, minBufSize/1024+1)
	for _, tc := range []struct {
		name       string
		key, value []byte
		wantFound  bool
		wantErr    error
	}{
		{"large entry on hit", key, large, true, ErrLargeEntry},
		{"large entry on miss", []byte("missing"), large, false, ErrLargeEntry},
		{"large key", make([]byte, 65536), original, false, ErrLargeKey},
	} {
		t.Run(tc.name, func(t *testing.T) {
			found, replaced, err := cache.Update(tc.key, func([]byte, bool) ([]byte, bool, int) {
				return tc.value, true, 0
			})
			if found != tc.wantFound || replaced || err != tc.wantErr {
				t.Errorf("Update = (%t, %t, %v), want (%t, false, %v)", found, replaced, err, tc.wantFound, tc.wantErr)
			}
			got, err := cache.Get(tc.key)
			if tc.wantFound {
				if err != nil || !bytes.Equal(got, original) {
					t.Errorf("Get = (%q, %v), want (%q, nil)", got, err, original)
				}
			} else if err != ErrNotFound {
				t.Errorf("Get error = %v, want %v", err, ErrNotFound)
			}
		})
	}
}

func TestBenchmarkCacheGetWithBuf(t *testing.T) {
	alloc := testing.Benchmark(BenchmarkCacheGetWithBuf).AllocsPerOp()
	if alloc > 0 {
		t.Errorf("current alloc count '%d' is higher than 0", alloc)
	}
}

func TestBenchmarkCacheSet(t *testing.T) {
	alloc := testing.Benchmark(BenchmarkCacheSet).AllocsPerOp()
	if alloc > 0 {
		t.Errorf("current alloc count '%d' is higher than 0", alloc)
	}
}

func TestExpireSecondsOverflowDoesNotWrap(t *testing.T) {
	timer := new(mockTimer)
	const now uint32 = 1_700_000_000
	timer.SetNowCallback(func() uint32 { return now })
	cache := NewCacheCustomTimer(1024*1024, timer)

	// now + uint32(expireSeconds) wraps to 0 → historically stored as no-expire.
	wrapToZero := int(^uint32(0) - now + 1)
	if err := cache.Set([]byte("k0"), []byte("v0"), wrapToZero); err != nil {
		t.Fatal(err)
	}
	_, expireAt, err := cache.GetWithExpiration([]byte("k0"))
	if err != nil {
		t.Fatal(err)
	}
	if expireAt == 0 {
		t.Fatalf("Set(..., expireSeconds=%d) stored expireAt=0 (never expires)", wrapToZero)
	}
	if expireAt <= now {
		t.Fatalf("expireAt=%d should be after now=%d", expireAt, now)
	}

	// wraps to a small past timestamp → historically an immediate miss.
	wrapToPast := int(^uint32(0) - now + 5) // sum == 4
	if err := cache.Set([]byte("k1"), []byte("v1"), wrapToPast); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.Get([]byte("k1")); err != nil {
		t.Fatalf("Set(..., expireSeconds=%d) should keep a future expiry; Get returned %v", wrapToPast, err)
	}

	// Historical truncation: expireSeconds = 2^32+60 must still mean ttl=60, not MaxUint32.
	trunc := int((uint64(1) << 32) + 60)
	if err := cache.Set([]byte("k2"), []byte("v2"), trunc); err != nil {
		t.Fatal(err)
	}
	_, expireAt, err = cache.GetWithExpiration([]byte("k2"))
	if err != nil {
		t.Fatal(err)
	}
	if expireAt != now+60 {
		t.Fatalf("truncated large expireSeconds: expireAt=%d, want %d", expireAt, now+60)
	}

	// Touch shares the wrap path.
	if err := cache.Set([]byte("k3"), []byte("v3"), 60); err != nil {
		t.Fatal(err)
	}
	if err := cache.Touch([]byte("k3"), wrapToZero); err != nil {
		t.Fatal(err)
	}
	_, expireAt, err = cache.GetWithExpiration([]byte("k3"))
	if err != nil {
		t.Fatal(err)
	}
	if expireAt == 0 {
		t.Fatalf("Touch(..., expireSeconds=%d) stored expireAt=0 (never expires)", wrapToZero)
	}
}

func TestCacheSizeAndSpaceUsage(t *testing.T) {
	const cacheSize = 512 * 1024
	cache := NewCache(cacheSize)

	if cache.TotalSize() != cacheSize {
		t.Fatalf("expected TotalSize %d, got %d", cacheSize, cache.TotalSize())
	}
	if cache.Size() != cacheSize {
		t.Fatalf("expected Size %d, got %d", cacheSize, cache.Size())
	}
	if cache.EntrySize() != 0 {
		t.Fatalf("expected initial EntrySize 0, got %d", cache.EntrySize())
	}
	if cache.EntryBytes() != 0 {
		t.Fatalf("expected initial EntryBytes 0, got %d", cache.EntryBytes())
	}
	if cache.UsedBytes() != 0 {
		t.Fatalf("expected initial UsedBytes 0, got %d", cache.UsedBytes())
	}
	if cache.SpaceUsage() != 0 {
		t.Fatalf("expected initial SpaceUsage 0, got %f", cache.SpaceUsage())
	}

	key1 := []byte("key-1")
	val1 := []byte("val-1")
	err := cache.Set(key1, val1, 0)
	if err != nil {
		t.Fatalf("unexpected error setting key1: %v", err)
	}

	// entryLen = ENTRY_HDR_SIZE (24) + len(key1) (5) + valCap (5) = 34
	expectedSize1 := int64(ENTRY_HDR_SIZE + len(key1) + len(val1))
	if cache.EntrySize() != expectedSize1 {
		t.Fatalf("expected EntrySize %d, got %d", expectedSize1, cache.EntrySize())
	}
	expectedUsage := float64(expectedSize1) / float64(cacheSize)
	if cache.SpaceUsage() != expectedUsage {
		t.Fatalf("expected SpaceUsage %f, got %f", expectedUsage, cache.SpaceUsage())
	}

	// In-place overwrite with same length value should preserve EntrySize
	val1Updated := []byte("val-2")
	err = cache.Set(key1, val1Updated, 0)
	if err != nil {
		t.Fatalf("unexpected error updating key1 in-place: %v", err)
	}
	if cache.EntrySize() != expectedSize1 {
		t.Fatalf("expected EntrySize %d after in-place update, got %d", expectedSize1, cache.EntrySize())
	}

	// Update with larger value requiring new capacity (capacity doubles from 5 to 10 to 20)
	val1Larger := []byte("val-1-longer-content")
	err = cache.Set(key1, val1Larger, 0)
	if err != nil {
		t.Fatalf("unexpected error updating key1 with larger value: %v", err)
	}
	// valCap doubles until >= len(val1Larger). 5 -> 10 -> 20. len("val-1-longer-content") = 20.
	expectedSizeUpdated := int64(ENTRY_HDR_SIZE + len(key1) + 20)
	if cache.EntrySize() != expectedSizeUpdated {
		t.Fatalf("expected EntrySize %d after larger update, got %d", expectedSizeUpdated, cache.EntrySize())
	}

	// Add second key
	key2 := []byte("key-2")
	val2 := []byte("val-2-data")
	err = cache.Set(key2, val2, 0)
	if err != nil {
		t.Fatalf("unexpected error setting key2: %v", err)
	}
	expectedSize2 := expectedSizeUpdated + int64(ENTRY_HDR_SIZE+len(key2)+len(val2))
	if cache.EntrySize() != expectedSize2 {
		t.Fatalf("expected EntrySize %d, got %d", expectedSize2, cache.EntrySize())
	}

	// Delete key1
	affected := cache.Del(key1)
	if !affected {
		t.Fatalf("expected key1 to be deleted")
	}
	expectedSizeAfterDel := int64(ENTRY_HDR_SIZE + len(key2) + len(val2))
	if cache.EntrySize() != expectedSizeAfterDel {
		t.Fatalf("expected EntrySize %d after Del, got %d", expectedSizeAfterDel, cache.EntrySize())
	}

	// Integer key SetInt / DelInt
	err = cache.SetInt(12345, []byte("int-val"), 0)
	if err != nil {
		t.Fatalf("unexpected error setting int key: %v", err)
	}
	expectedWithInt := expectedSizeAfterDel + int64(ENTRY_HDR_SIZE+8+7)
	if cache.EntrySize() != expectedWithInt {
		t.Fatalf("expected EntrySize %d after SetInt, got %d", expectedWithInt, cache.EntrySize())
	}
	affected = cache.DelInt(12345)
	if !affected {
		t.Fatalf("expected int key to be deleted")
	}
	if cache.EntrySize() != expectedSizeAfterDel {
		t.Fatalf("expected EntrySize %d after DelInt, got %d", expectedSizeAfterDel, cache.EntrySize())
	}

	// Clear cache
	cache.Clear()
	if cache.EntrySize() != 0 {
		t.Fatalf("expected EntrySize 0 after Clear, got %d", cache.EntrySize())
	}
	if cache.SpaceUsage() != 0 {
		t.Fatalf("expected SpaceUsage 0 after Clear, got %f", cache.SpaceUsage())
	}
}

func TestEvictCountAndAverageEvictLifetime(t *testing.T) {
	var currentTime uint32 = 1000
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 {
		return atomic.LoadUint32(&currentTime)
	})

	cache := NewCacheCustomTimer(minBufSize, timer)

	if cache.EvictCount() != 0 {
		t.Fatalf("expected initial EvictCount 0, got %d", cache.EvictCount())
	}
	if cache.EvictionCount() != 0 {
		t.Fatalf("expected initial EvictionCount 0, got %d", cache.EvictionCount())
	}
	if cache.AverageEvictLifetime() != 0 {
		t.Fatalf("expected initial AverageEvictLifetime 0, got %d", cache.AverageEvictLifetime())
	}
	if cache.AverageEvictedLifetime() != 0 {
		t.Fatalf("expected initial AverageEvictedLifetime 0, got %d", cache.AverageEvictedLifetime())
	}

	// Populate initial entries at timestamp 1000 that comfortably fit in cache without evictions
	val := make([]byte, 80)
	const batch1 = 1500
	for i := 0; i < batch1; i++ {
		key := []byte(strconv.Itoa(i))
		if err := cache.Set(key, val, 0); err != nil {
			t.Fatalf("failed to set key %d: %v", i, err)
		}
	}

	if cache.EvictCount() != 0 {
		t.Fatalf("expected 0 evictions after batch1, got %d", cache.EvictCount())
	}

	// Advance time by 10 seconds before inserting batch 2 to induce evictions of batch 1 entries
	atomic.StoreUint32(&currentTime, 1010)
	const batch2 = 1500
	const total = batch1 + batch2
	for i := batch1; i < total; i++ {
		key := []byte(strconv.Itoa(i))
		if err := cache.Set(key, val, 0); err != nil {
			t.Fatalf("failed to set key %d: %v", i, err)
		}
	}

	evictCount := cache.EvictCount()
	if evictCount == 0 {
		t.Fatalf("expected evictions to occur, got 0")
	}
	if cache.EvictionCount() != evictCount {
		t.Fatalf("expected EvictionCount to equal EvictCount %d, got %d", evictCount, cache.EvictionCount())
	}

	// Since no entries expired, entryCount + evictCount must equal total unique keys inserted
	if cache.EntryCount()+evictCount != int64(total) {
		t.Fatalf("expected EntryCount (%d) + EvictCount (%d) == %d", cache.EntryCount(), evictCount, total)
	}

	// All evicted entries were from batch1 (inserted at 1000, evicted at 1010), so average lifetime is 10s
	avgLifetime := cache.AverageEvictLifetime()
	if avgLifetime != 10 {
		t.Fatalf("expected AverageEvictLifetime 10s, got %d", avgLifetime)
	}
	if cache.AverageEvictedLifetime() != avgLifetime {
		t.Fatalf("expected AverageEvictedLifetime to equal AverageEvictLifetime %d, got %d", avgLifetime, cache.AverageEvictedLifetime())
	}

	// ResetStatistics resets EvictCount and AverageEvictLifetime, but preserves EntryCount and EntrySize
	entryCountBefore := cache.EntryCount()
	entrySizeBefore := cache.EntrySize()
	cache.ResetStatistics()

	if cache.EvictCount() != 0 {
		t.Fatalf("expected EvictCount 0 after ResetStatistics, got %d", cache.EvictCount())
	}
	if cache.AverageEvictLifetime() != 0 {
		t.Fatalf("expected AverageEvictLifetime 0 after ResetStatistics, got %d", cache.AverageEvictLifetime())
	}
	if cache.EntryCount() != entryCountBefore {
		t.Fatalf("expected EntryCount to remain %d, got %d", entryCountBefore, cache.EntryCount())
	}
	if cache.EntrySize() != entrySizeBefore {
		t.Fatalf("expected EntrySize to remain %d, got %d", entrySizeBefore, cache.EntrySize())
	}
}

func TestEvictLifetimeClockRollback(t *testing.T) {
	var currentTime uint32 = 2000
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 {
		return atomic.LoadUint32(&currentTime)
	})

	cache := NewCacheCustomTimer(minBufSize, timer)
	val := make([]byte, 100)
	n := 8000

	for i := 0; i < n/2; i++ {
		key := []byte(strconv.Itoa(i))
		if err := cache.Set(key, val, 0); err != nil {
			t.Fatalf("failed to set key %d: %v", i, err)
		}
	}

	// Simulate clock rollback to timestamp before entries were created
	atomic.StoreUint32(&currentTime, 1900)
	for i := n / 2; i < n; i++ {
		key := []byte(strconv.Itoa(i))
		if err := cache.Set(key, val, 0); err != nil {
			t.Fatalf("failed to set key %d: %v", i, err)
		}
	}

	if cache.EvictCount() == 0 {
		t.Fatalf("expected evictions to occur")
	}
	if cache.AverageEvictLifetime() < 0 {
		t.Fatalf("AverageEvictLifetime must not be negative on clock rollback, got %d", cache.AverageEvictLifetime())
	}
}

func TestEntrySizeExpiredKeyCleanedUp(t *testing.T) {
	var currentTime uint32 = 1000
	timer := new(mockTimer)
	timer.SetNowCallback(func() uint32 {
		return atomic.LoadUint32(&currentTime)
	})

	cache := NewCacheCustomTimer(minBufSize, timer)
	key := []byte("expiring-key")
	val := []byte("expiring-val")

	if err := cache.Set(key, val, 5); err != nil {
		t.Fatalf("unexpected error setting key: %v", err)
	}

	expectedSize := int64(ENTRY_HDR_SIZE + len(key) + len(val))
	if cache.EntrySize() != expectedSize {
		t.Fatalf("expected EntrySize %d, got %d", expectedSize, cache.EntrySize())
	}

	// Advance time past expiration
	atomic.StoreUint32(&currentTime, 1010)

	// Access key to trigger lazy expiration cleanup
	_, err := cache.Get(key)
	if err != ErrNotFound {
		t.Fatalf("expected ErrNotFound for expired key, got %v", err)
	}

	if cache.EntrySize() != 0 {
		t.Fatalf("expected EntrySize 0 after expired key cleanup, got %d", cache.EntrySize())
	}
	if cache.ExpiredCount() != 1 {
		t.Fatalf("expected ExpiredCount 1, got %d", cache.ExpiredCount())
	}
	if cache.EvictCount() != 0 {
		t.Fatalf("expired key should not increment EvictCount, got %d", cache.EvictCount())
	}
}

func TestConcurrentEntrySizeAndEviction(t *testing.T) {
	const cacheSize = 512 * 1024
	cache := NewCache(cacheSize)
	const goroutines = 8
	const opsPerGoroutine = 500

	var wg sync.WaitGroup
	wg.Add(goroutines)

	for g := 0; g < goroutines; g++ {
		go func(gid int) {
			defer wg.Done()
			for i := 0; i < opsPerGoroutine; i++ {
				key := []byte(fmt.Sprintf("k-%d-%d", gid, i))
				val := []byte(fmt.Sprintf("v-%d-%d-longer-payload-content", gid, i))
				_ = cache.Set(key, val, 0)
				if i%3 == 0 {
					_ = cache.Del(key)
				}
				usage := cache.SpaceUsage()
				if usage < 0 || usage > 1.0 {
					t.Errorf("SpaceUsage out of bounds: %f", usage)
				}
				entrySize := cache.EntrySize()
				if entrySize < 0 || entrySize > int64(cacheSize) {
					t.Errorf("EntrySize out of bounds: %d", entrySize)
				}
			}
		}(g)
	}

	wg.Wait()

	if cache.EntrySize() < 0 {
		t.Fatalf("final EntrySize must not be negative: %d", cache.EntrySize())
	}
	if cache.SpaceUsage() < 0 || cache.SpaceUsage() > 1.0 {
		t.Fatalf("final SpaceUsage out of bounds: %f", cache.SpaceUsage())
	}
}
