package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func swapZxingTargets(targets []string) func() {
	original := zxingTargetsFn
	zxingTargetsFn = func() []string { return targets }
	return func() { zxingTargetsFn = original }
}

func swapZxingRetryDelay(delay time.Duration) func() {
	original := zxingRetryDelay
	zxingRetryDelay = delay
	return func() { zxingRetryDelay = original }
}

func TestDownloadZxingJarRetriesAndFallsBackAcrossMirrors(t *testing.T) {
	defer swapZxingRetryDelay(time.Millisecond)()
	var throttled, healthy int
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		throttled++
		http.Error(w, "throttled", http.StatusTooManyRequests)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		healthy++
		_, _ = w.Write([]byte("jar-bytes"))
	}))
	defer second.Close()
	defer swapZxingTargets([]string{first.URL, second.URL})()
	data, err := downloadZxingJar(func([]byte) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "jar-bytes" {
		t.Fatalf("returned %q", data)
	}
	if throttled != 3 {
		t.Fatalf("throttled mirror attempts = %d, want 3", throttled)
	}
	if healthy != 1 {
		t.Fatalf("healthy mirror attempts = %d, want 1", healthy)
	}
}

func TestDownloadZxingJarSkipsDefinitiveFailuresAndBadContent(t *testing.T) {
	defer swapZxingRetryDelay(time.Millisecond)()
	var missing, corrupt, good int
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		missing++
		http.NotFound(w, r)
	}))
	defer first.Close()
	second := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		corrupt++
		_, _ = w.Write([]byte("corrupt"))
	}))
	defer second.Close()
	third := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		good++
		_, _ = w.Write([]byte("good"))
	}))
	defer third.Close()
	defer swapZxingTargets([]string{first.URL, second.URL, third.URL})()
	data, err := downloadZxingJar(func(data []byte) bool { return string(data) == "good" })
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "good" {
		t.Fatalf("returned %q", data)
	}
	if missing != 1 || corrupt != 1 || good != 1 {
		t.Fatalf("attempts: missing=%d corrupt=%d good=%d, want 1/1/1", missing, corrupt, good)
	}
}

func TestDownloadZxingJarReportsLastMirrorWhenAllFail(t *testing.T) {
	defer swapZxingRetryDelay(time.Millisecond)()
	var calls int
	broken := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer broken.Close()
	defer swapZxingTargets([]string{broken.URL, broken.URL})()
	_, err := downloadZxingJar(func([]byte) bool { return true })
	if err == nil {
		t.Fatal("expected an error when every mirror fails")
	}
	if calls != 6 {
		t.Fatalf("total attempts = %d, want 6", calls)
	}
}
