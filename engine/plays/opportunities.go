package plays

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

const (
	opportunityFile    = "opportunities.json"
	opportunityRead    = "GET /api/plays/opportunities"
	opportunityAdd     = "POST /api/plays/opportunities"
	opportunityLimit   = 250
	opportunityLength  = 500
	opportunityBody    = 4096
	opportunityContext = 8
)

//go:embed opportunity-cases.json
var opportunityCases []byte

// Desk observations are research analogies and never serve as live news.
func (s *Store) observations() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{}, s.opportunities...)
}

func (s *Service) addObservation(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Thesis string `json:"thesis"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, opportunityBody)).Decode(&input); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	thesis := strings.TrimSpace(input.Thesis)
	if thesis == "" || len([]rune(thesis)) > opportunityLength {
		writeErr(w, http.StatusBadRequest, errors.New("enter an observation of 1 to 500 characters"))
		return
	}
	store := s.Store
	store.mu.Lock()
	defer store.mu.Unlock()
	for _, saved := range store.opportunities {
		if saved == thesis {
			writeJSON(w, http.StatusOK, store.opportunities)
			return
		}
	}
	if len(store.opportunities) >= opportunityLimit {
		writeErr(w, http.StatusConflict, errors.New("desk notebook is full"))
		return
	}
	next := append([]string{thesis}, store.opportunities...)
	if err := store.write(opportunityFile, next); err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	store.opportunities = next
	writeJSON(w, http.StatusCreated, next)
}
