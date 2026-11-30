package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	TEST_UPDATE_STATE = `{"beat_at":999990000,"update":{"managed":true,"mode":"ask","phase":"ready","current":{"tag":"release-a"},"available":{"tag":"release-b"}}}`
	TEST_NO_UPDATE    = `{"beat_at":999990000,"update":null}`
	TEST_UPDATE_PATH  = "/api/update"
)

func writeUpdateState(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), TEST_STATE_FILE)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestUpdateStateIsServedOnlyWhileTheSupervisorWrites(t *testing.T) {
	path := writeUpdateState(t, TEST_UPDATE_STATE)
	if got := string(readUpdate(path, TEST_NOW_MS)); !strings.Contains(got, `"release-b"`) {
		t.Fatalf("got %s, want the supervisor's update block", got)
	}
	for name, got := range map[string]string{
		"no file":      string(readUpdate(filepath.Join(t.TempDir(), TEST_STATE_FILE), TEST_NOW_MS)),
		"no path":      string(readUpdate("", TEST_NOW_MS)),
		"stale":        string(readUpdate(path, TEST_NOW_MS+SUPERVISOR_STALE_MS*2)),
		"not a server": string(readUpdate(writeUpdateState(t, TEST_NO_UPDATE), TEST_NOW_MS)),
	} {
		if got != UPDATE_NOT_MANAGED {
			t.Errorf("%s: got %s, want %s", name, got, UPDATE_NOT_MANAGED)
		}
	}
}

func TestUpdateRequestsNeedTheLocalDeskAndAKnownAction(t *testing.T) {
	path := writeUpdateState(t, strings.Replace(TEST_UPDATE_STATE, "999990000", "99999999999999", 1))
	allowed := false
	ask := updateRoutes(path, func(*http.Request) bool { return allowed })[ROUTE_UPDATE_ASK]
	post := func(body string) int {
		rec := httptest.NewRecorder()
		ask.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, TEST_UPDATE_PATH, strings.NewReader(body)))
		return rec.Code
	}
	request := filepath.Join(filepath.Dir(path), UPDATE_REQUESTS[UPDATE_INSTALL][0])
	if code := post(`{"action":"install"}`); code != http.StatusForbidden {
		t.Fatalf("a remote viewer got %d, want 403", code)
	}
	allowed = true
	for _, body := range []string{`{"action":"../../etc/passwd"}`, `{"action":""}`, `not json`} {
		if code := post(body); code != http.StatusBadRequest {
			t.Fatalf("%s: got %d, want 400", body, code)
		}
	}
	if _, err := os.Stat(request); err == nil {
		t.Fatal("a refused request still left a file for the supervisor")
	}
	if code := post(`{"action":"install"}`); code != http.StatusAccepted {
		t.Fatalf("the local desk got %d, want 202", code)
	}
	if _, err := os.Stat(request); err != nil {
		t.Fatalf("no request file for the supervisor: %v", err)
	}
	if code := post(`{"action":"auto"}`); code != http.StatusAccepted {
		t.Fatalf("auto: got %d, want 202", code)
	}
	if mode, _ := os.ReadFile(filepath.Join(filepath.Dir(path), UPDATE_MODE_FILE)); string(mode) != UPDATE_MODE_AUTO {
		t.Fatalf("the mode request holds %q, want %q", mode, UPDATE_MODE_AUTO)
	}
	unmanaged := updateRoutes(writeUpdateState(t, TEST_NO_UPDATE), func(*http.Request) bool { return true })[ROUTE_UPDATE_ASK]
	rec := httptest.NewRecorder()
	unmanaged.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, TEST_UPDATE_PATH, strings.NewReader(`{"action":"install"}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("a machine that is no server got %d, want 409", rec.Code)
	}
}
