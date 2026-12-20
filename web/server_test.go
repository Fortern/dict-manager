package web_test

import (
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"dict-manager/dictionary"
	"dict-manager/web"

	_ "github.com/mattn/go-sqlite3"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()

	db, err := sql.Open("sqlite3", "file:"+t.Name()+"?mode=memory&cache=shared")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})

	catalog := dictionary.NewCatalog(db)
	if err := catalog.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return web.New(catalog, logger).Handler()
}

func performRequest(handler http.Handler, method, target, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func TestStaticPage(t *testing.T) {
	handler := web.New(nil, nil).Handler()
	for _, test := range []struct {
		path, mediaType string
	}{
		{"/", "text/html"},
		{"/static/app.js", "text/javascript"},
		{"/static/style.css", "text/css"},
		{"/static/book.svg", "image/svg+xml"},
		{"/static/empty.svg", "image/svg+xml"},
	} {
		t.Run(test.path, func(t *testing.T) {
			response := performRequest(handler, http.MethodGet, test.path, "")
			if response.Code != http.StatusOK || response.Body.Len() == 0 {
				t.Fatalf("status = %d, body length = %d", response.Code, response.Body.Len())
			}
			got, _, err := mime.ParseMediaType(response.Header().Get("Content-Type"))
			if err != nil || got != test.mediaType {
				t.Errorf("content type = %q, want %q (error: %v)", got, test.mediaType, err)
			}
		})
	}
}

func TestRoutes(t *testing.T) {
	handler := newTestHandler(t)

	tests := []struct {
		name       string
		method     string
		target     string
		wantStatus int
		wantBody   string
	}{
		{name: "api ping", method: http.MethodGet, target: "/dicts/ping", wantStatus: http.StatusOK, wantBody: `"version":"1.1"`},
		{name: "categories", method: http.MethodGet, target: "/dicts/category", wantStatus: http.StatusOK, wantBody: `"Development"`},
		{name: "invalid dictionary", method: http.MethodGet, target: "/dicts/dict/unknown?category=1", wantStatus: http.StatusBadRequest, wantBody: `"error"`},
		{name: "invalid category", method: http.MethodGet, target: "/dicts/dict/en_words?category=abc", wantStatus: http.StatusBadRequest, wantBody: `"error"`},
		{name: "empty category", method: http.MethodGet, target: "/dicts/dict/en_words?category=", wantStatus: http.StatusBadRequest, wantBody: `"error"`},
		{name: "unknown route", method: http.MethodGet, target: "/dicts/unknown", wantStatus: http.StatusNotFound, wantBody: "404"},
		{name: "method not allowed", method: http.MethodPut, target: "/dicts/category", wantStatus: http.StatusMethodNotAllowed, wantBody: "Method Not Allowed"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := performRequest(handler, test.method, test.target, "")
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.wantStatus, response.Body.String())
			}
			if !strings.Contains(response.Body.String(), test.wantBody) {
				t.Errorf("body %q does not contain %q", response.Body.String(), test.wantBody)
			}
		})
	}
}

func TestListCategoriesFilter(t *testing.T) {
	handler := newTestHandler(t)
	const path = "/dicts/dict/en_words"
	add := performRequest(handler, http.MethodPost, path, `[
		{"word":"Spigot","reading":"Spigot","category":8},
		{"word":"Golang","reading":"Golang","category":4}
	]`)
	if add.Code != http.StatusOK {
		t.Fatalf("add status = %d; body = %s", add.Code, add.Body.String())
	}
	for _, test := range []struct {
		query string
		want  int
	}{
		{"", 2},
		{"?category=8", 1},
		{"?category=1", 0},
	} {
		response := performRequest(handler, http.MethodGet, path+test.query, "")
		var entries []dictionary.Entry
		if err := json.NewDecoder(response.Body).Decode(&entries); err != nil {
			t.Fatal(err)
		}
		if response.Code != http.StatusOK || len(entries) != test.want {
			t.Fatalf("GET %s: status = %d, entries = %v, want %d", path+test.query, response.Code, entries, test.want)
		}
		if test.query == "?category=8" && entries[0].Word != "Spigot" {
			t.Errorf("unexpected category 8 entry: %+v", entries[0])
		}
	}
}

func TestEnglishWordLifecycle(t *testing.T) {
	handler := newTestHandler(t)

	addResponse := performRequest(
		handler,
		http.MethodPost,
		"/dicts/dict/en_words",
		`[{"word":"Spigot","reading":"Spigot","category":8}]`,
	)
	if addResponse.Code != http.StatusOK {
		t.Fatalf("add status = %d; body = %s", addResponse.Code, addResponse.Body.String())
	}
	mediaType, _, err := mime.ParseMediaType(addResponse.Header().Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	if mediaType != "application/json" {
		t.Errorf("unexpected content type: %q", mediaType)
	}

	listResponse := performRequest(handler, http.MethodGet, "/dicts/dict/en_words?category=8", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status = %d; body = %s", listResponse.Code, listResponse.Body.String())
	}
	var entries []dictionary.Entry
	if err := json.NewDecoder(listResponse.Body).Decode(&entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Word != "Spigot" {
		t.Fatalf("unexpected entries: %#v", entries)
	}

	exportResponse := performRequest(handler, http.MethodGet, "/dicts/export/en_words", "")
	if exportResponse.Code != http.StatusOK {
		t.Fatalf("export status = %d; body = %s", exportResponse.Code, exportResponse.Body.String())
	}
	if got := exportResponse.Header().Get("Content-Disposition"); got != "attachment; filename=common_en.dict.yaml" {
		t.Errorf("unexpected content disposition: %q", got)
	}
	if !strings.Contains(exportResponse.Body.String(), "Spigot\tSpigot\n") {
		t.Errorf("unexpected export body: %q", exportResponse.Body.String())
	}

	form := url.Values{"id": {strconv.Itoa(entries[0].ID)}}.Encode()
	request := httptest.NewRequest(http.MethodDelete, "/dicts/dict/en_words", strings.NewReader(form))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("delete status = %d; body = %s", response.Code, response.Body.String())
	}

	listResponse = performRequest(handler, http.MethodGet, "/dicts/dict/en_words?category=8", "")
	if listResponse.Code != http.StatusOK || strings.TrimSpace(listResponse.Body.String()) != "[]" {
		t.Errorf("expected empty list after delete; status = %d, body = %s", listResponse.Code, listResponse.Body.String())
	}
}

func TestUpsertValidation(t *testing.T) {
	handler := newTestHandler(t)

	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantBody   string
	}{
		{name: "malformed JSON", body: "", wantStatus: http.StatusBadRequest, wantBody: `"error"`},
		{
			name:       "invalid word",
			body:       `[{"word":"","reading":"x","category":1}]`,
			wantStatus: http.StatusOK,
			wantBody:   `"error_words":[""]`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := performRequest(handler, http.MethodPost, "/dicts/dict/en_words", test.body)
			if response.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.wantStatus, response.Body.String())
			}
			if !strings.Contains(response.Body.String(), test.wantBody) {
				t.Errorf("body %q does not contain %q", response.Body.String(), test.wantBody)
			}
		})
	}
}
