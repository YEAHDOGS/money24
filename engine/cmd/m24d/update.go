package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Updates from the desk. On a machine installed as a server, the supervisor (scripts/self-update.js)
// finds each newer signed release, builds it beside the running one, and writes what it knows into its
// state file. GET /api/update serves that to every device's desk, so each can say "Update ready".
// POST /api/update leaves a request file beside the state file, which the supervisor acts on within a
// second: install, check now, roll back, or change whether updates install on their own.
// Nothing here can choose what gets installed: that is always the newest release signed by the key the
// server pinned (docs/SERVER.md). The desk only says when.
const (
	ROUTE_UPDATE       = "GET /api/update"
	ROUTE_UPDATE_ASK   = "POST /api/update"
	UPDATE_BODY_MAX    = 256
	UPDATE_FILE_PERMS  = 0o600
	UPDATE_INSTALL     = "install"  // check now and install what is found
	UPDATE_CHECK       = "check"    // check now
	UPDATE_ROLLBACK    = "rollback" // go back to the release before
	UPDATE_MODE_ASK    = "ask"      // offer updates in the desk
	UPDATE_MODE_AUTO   = "auto"     // install updates with no one touching it
	UPDATE_MODE_FILE   = "update.mode"
	UPDATE_NOT_MANAGED = `{"managed":false}` // not a server install, or its supervisor is not writing
	UPDATE_BAD_ACTION  = `send {"action": "install" | "check" | "rollback" | "ask" | "auto"}`
	UPDATE_LOCAL_ONLY  = "updates are installed from the desk on the server itself, or on a PC connected to it"
	UPDATE_NO_SERVER   = "this machine is not installed as a server, so it has no updates to install"
)

// UPDATE_REQUESTS maps an action to the request file the supervisor looks for, and what the file holds.
var UPDATE_REQUESTS = map[string][2]string{
	UPDATE_INSTALL:   {"update.now", ""},
	UPDATE_CHECK:     {"update.check", ""},
	UPDATE_ROLLBACK:  {"rollback.now", ""},
	UPDATE_MODE_ASK:  {UPDATE_MODE_FILE, UPDATE_MODE_ASK},
	UPDATE_MODE_AUTO: {UPDATE_MODE_FILE, UPDATE_MODE_AUTO},
}

// readUpdate returns the update block of the supervisor's state file as it was written, or
// UPDATE_NOT_MANAGED when there is none or the supervisor has stopped writing.
func readUpdate(path string, now int64) json.RawMessage {
	off := json.RawMessage(UPDATE_NOT_MANAGED)
	if path == "" {
		return off
	}
	f, err := os.Open(path)
	if err != nil {
		return off
	}
	defer f.Close()
	var file struct {
		BeatAt int64           `json:"beat_at"`
		Update json.RawMessage `json:"update"`
	}
	if err := json.NewDecoder(io.LimitReader(f, SUPERVISOR_FILE_MAX)).Decode(&file); err != nil {
		return off
	}
	if len(file.Update) == 0 || string(file.Update) == "null" || now-file.BeatAt > SUPERVISOR_STALE_MS {
		return off
	}
	return file.Update
}

// updateRoutes serves the update state to anyone the runner lets read, and takes requests from whoever
// mayWrite allows: the desk on this machine, as for every other write.
func updateRoutes(statePath string, mayWrite func(*http.Request) bool) map[string]http.Handler {
	read := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(readUpdate(statePath, time.Now().UnixMilli()))
	})
	ask := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if mayWrite == nil || !mayWrite(r) {
			http.Error(w, UPDATE_LOCAL_ONLY, http.StatusForbidden)
			return
		}
		var body struct {
			Action string `json:"action"`
		}
		err := json.NewDecoder(io.LimitReader(r.Body, UPDATE_BODY_MAX)).Decode(&body)
		request, known := UPDATE_REQUESTS[body.Action]
		if err != nil || !known {
			http.Error(w, UPDATE_BAD_ACTION, http.StatusBadRequest)
			return
		}
		if string(readUpdate(statePath, time.Now().UnixMilli())) == UPDATE_NOT_MANAGED {
			http.Error(w, UPDATE_NO_SERVER, http.StatusConflict)
			return
		}
		if err := os.WriteFile(filepath.Join(filepath.Dir(statePath), request[0]), []byte(request[1]), UPDATE_FILE_PERMS); err != nil {
			http.Error(w, "could not leave the request for the supervisor", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		json.NewEncoder(w).Encode(map[string]string{"asked": body.Action})
	})
	return map[string]http.Handler{ROUTE_UPDATE: read, ROUTE_UPDATE_ASK: ask}
}
