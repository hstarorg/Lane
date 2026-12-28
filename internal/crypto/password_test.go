package crypto

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected hash format: %q", hash)
	}

	ok, err := VerifyPassword("correct-horse-battery-staple", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password to verify, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil || ok {
		t.Fatalf("expected wrong password to fail, ok=%v err=%v", ok, err)
	}

	hash2, err := HashPassword("correct-horse-battery-staple")
	if err != nil {
		t.Fatalf("second HashPassword: %v", err)
	}
	if hash == hash2 {
		t.Fatalf("expected unique random salt per hash")
	}

	for _, bad := range []string{"", "plain", "$bcrypt$v=1$m=1,t=1,p=1$aa$bb", "$argon2id$v=99$m=1,t=1,p=1$aa$bb"} {
		if _, err := VerifyPassword("anything", bad); !errors.Is(err, ErrInvalidHash) {
			t.Fatalf("VerifyPassword(%q) err = %v, want ErrInvalidHash", bad, err)
		}
	}
}

func TestArgonConcurrencySemaphoreBoundsParallelHashes(t *testing.T) {
	hash, err := HashPassword("bounded-memory-test")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	// Fill all concurrency slots to prove VerifyPassword blocks until a slot frees.
	for range argonMaxConcurrency {
		argonSem <- struct{}{}
	}
	released := false
	defer func() {
		if !released {
			for range argonMaxConcurrency {
				<-argonSem
			}
		}
	}()

	done := make(chan bool, 1)
	go func() {
		ok, err := VerifyPassword("bounded-memory-test", hash)
		done <- (err == nil && ok)
	}()

	select {
	case <-done:
		t.Fatal("VerifyPassword completed while Argon2id semaphore was full")
	case <-time.After(30 * time.Millisecond):
	}

	for range argonMaxConcurrency {
		<-argonSem
	}
	released = true

	select {
	case ok := <-done:
		if !ok {
			t.Fatal("expected VerifyPassword to succeed after semaphore release")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("VerifyPassword did not complete after semaphore release")
	}
}
