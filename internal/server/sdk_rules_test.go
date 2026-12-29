package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ARasheed21/semaflag/internal/evaluate"
	"github.com/ARasheed21/semaflag/internal/rules"
	"github.com/ARasheed21/semaflag/internal/store"
	"github.com/ARasheed21/semaflag/internal/testdb"
)

func ask(handler http.Handler, authorization, have string) *httptest.ResponseRecorder {
	request := httptest.NewRequest("GET", "/v1/sdk/rules", nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	if have != "" {
		request.Header.Set("If-None-Match", have)
	}
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

// PRD requirements R5 and R9, from the saved flag to the answer.
func TestSDKRules(t *testing.T) {
	address := testdb.New(t)
	if _, err := store.Migrate(t.Context(), address); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(t.Context(), address+"&role=semaflag_service")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.CreateProject(t.Context(), "ahmed", "shop"); err != nil {
		t.Fatal(err)
	}
	settings := evaluate.Settings{
		OffVariant: "off", Default: evaluate.Serve{Variant: "on"},
		Variants: map[string]json.RawMessage{"on": json.RawMessage("true"), "off": json.RawMessage("false")},
	}
	if err := db.CreateFlag(t.Context(), "ahmed", "shop", "new-checkout", evaluate.Boolean, settings); err != nil {
		t.Fatal(err)
	}
	ref := store.FlagRef{Project: "shop", Environment: "production", Flag: "new-checkout"}
	if _, err := db.UpdateFlag(t.Context(), "ahmed", ref, 1, true, settings); err != nil {
		t.Fatal(err)
	}
	newKey := func(environment string) (id, key string) {
		id, key, err := db.CreateSDKKey(t.Context(), "ahmed", "shop", environment, "marketplace")
		if err != nil {
			t.Fatal(err)
		}
		return id, key
	}
	_, production := newKey("production")
	_, development := newKey("development")
	revokedID, revoked := newKey("production")
	if err := db.RevokeSDKKey(t.Context(), "ahmed", revokedID); err != nil {
		t.Fatal(err)
	}

	memory := &rules.Memory{}
	if err := memory.Reload(t.Context(), db.Load); err != nil {
		t.Fatal(err)
	}
	// From here on every answer must come from memory.
	db.Close()
	handler := Handler(memory)

	for name, authorization := range map[string]string{
		"no key": "", "unknown": "Bearer wrong", "revoked": "Bearer " + revoked,
		"another scheme": "Basic " + production, "key alone": production,
	} {
		t.Run(name, func(t *testing.T) {
			response := ask(handler, authorization, "")
			if response.Code != http.StatusUnauthorized || strings.Contains(response.Body.String(), "flags") {
				t.Errorf("got %d: %s", response.Code, response.Body)
			}
		})
	}

	first := ask(handler, "Bearer "+production, "")
	if first.Code != http.StatusOK || !strings.Contains(first.Body.String(), `"enabled":true`) {
		t.Fatalf("production got %d: %s", first.Code, first.Body)
	}
	other := ask(handler, "Bearer "+development, "")
	if other.Code != http.StatusOK || !strings.Contains(other.Body.String(), `"enabled":false`) {
		t.Errorf("development got %d: %s", other.Code, other.Body)
	}

	etag := first.Header().Get("ETag")
	// A proxy that compresses answers marks the ETag as weak with W/.
	for _, have := range []string{etag, "W/" + etag} {
		same := ask(handler, "Bearer "+production, have)
		if same.Code != http.StatusNotModified || same.Body.Len() != 0 {
			t.Errorf("with the newest rules got %d and %d bytes, want an empty 304", same.Code, same.Body.Len())
		}
	}
	if changed := ask(handler, "Bearer "+production, `"older"`); changed.Code != http.StatusOK {
		t.Errorf("with older rules got %d, want 200", changed.Code)
	}
	if refused := ask(handler, "Bearer "+revoked, etag); refused.Code != http.StatusUnauthorized {
		t.Errorf("a revoked key with the newest rules got %d, want 401", refused.Code)
	}
}
