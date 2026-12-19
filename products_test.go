package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/MonkyMars/gecho"
)

type fakeProductRepository struct {
	created     Product
	createErr   error
	listLimit   int
	listSort    string
	listCalls   int
	createCalls int
	updateCalls int
}

func (f *fakeProductRepository) Create(_ context.Context, product Product) (Product, error) {
	f.createCalls++
	f.created = product
	product.ID = "8491f265-def5-4e11-babf-2f7a268f9576"
	return product, f.createErr
}

func (*fakeProductRepository) Get(context.Context, string, bool) (Product, error) {
	return Product{}, nil
}

func (f *fakeProductRepository) List(_ context.Context, limit int, sort string) ([]Product, error) {
	f.listCalls++
	f.listLimit = limit
	f.listSort = sort
	return []Product{}, nil
}

func (f *fakeProductRepository) Update(context.Context, Product) (Product, error) {
	f.updateCalls++
	return Product{}, nil
}

func (*fakeProductRepository) Delete(context.Context, string) error {
	return nil
}

func newTestMux(repository productRepository) http.Handler {
	logger := gecho.NewLogger(gecho.NewConfig(
		gecho.WithOutput(&bytes.Buffer{}),
		gecho.WithErrorOutput(&bytes.Buffer{}),
		gecho.WithColorize(false),
	))
	mux := http.NewServeMux()
	registerProductRoutes(mux, repository, logger)
	return mux
}

func newJSONRequest(method, target, body string) *http.Request {
	request := httptest.NewRequest(method, target, bytes.NewBufferString(body))
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestCreateProductTrimsFieldsAndReturnsDocumentedEnvelope(t *testing.T) {
	repository := &fakeProductRepository{}
	request := newJSONRequest(http.MethodPost, "/products/create",
		`{"data":{"product":{"name":"  oat   milk ","brand":" Freshify ","barcode":"00123"}}}`,
	)
	response := httptest.NewRecorder()

	newTestMux(repository).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body: %s", response.Code, http.StatusOK, response.Body)
	}
	if repository.createCalls != 1 || repository.created.Name != "oat milk" ||
		repository.created.Brand != "Freshify" || repository.created.Barcode != "00123" {
		t.Fatalf("unexpected repository create input: %+v", repository.created)
	}
	var body struct {
		Status  int  `json:"status"`
		Success bool `json:"success"`
		Data    struct {
			Product Product `json:"product"`
		} `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Status != http.StatusOK || !body.Success ||
		body.Data.Product.ID != "8491f265-def5-4e11-babf-2f7a268f9576" {
		t.Fatalf("unexpected response envelope: %+v", body)
	}
}

func TestCreateDuplicateDoesNotUpdateProduct(t *testing.T) {
	repository := &fakeProductRepository{createErr: errProductExists}
	request := newJSONRequest(http.MethodPost, "/products/create",
		`{"data":{"product":{"name":"oat milk","brand":"Freshify","barcode":"00123"}}}`,
	)
	response := httptest.NewRecorder()

	newTestMux(repository).ServeHTTP(response, request)

	if response.Code != http.StatusConflict || repository.createCalls != 1 || repository.updateCalls != 0 {
		t.Fatalf("status=%d create calls=%d update calls=%d", response.Code, repository.createCalls, repository.updateCalls)
	}
}

func TestEditRequiresExplicitEditFlag(t *testing.T) {
	repository := &fakeProductRepository{}
	request := newJSONRequest(http.MethodPatch, "/products/edit",
		`{"data":{"product":{"id":"8491f265-def5-4e11-babf-2f7a268f9576","name":"oat milk","brand":"Freshify","barcode":"00123"}}}`,
	)
	response := httptest.NewRecorder()

	newTestMux(repository).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest || repository.updateCalls != 0 {
		t.Fatalf("status=%d update calls=%d", response.Code, repository.updateCalls)
	}
}

func TestProductListValidatesAndAppliesFilters(t *testing.T) {
	repository := &fakeProductRepository{}
	handler := newTestMux(repository)

	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, httptest.NewRequest(http.MethodGet, "/products/get?limit=101", nil))
	if invalid.Code != http.StatusBadRequest || repository.listCalls != 0 {
		t.Fatalf("invalid limit status=%d list calls=%d", invalid.Code, repository.listCalls)
	}

	valid := httptest.NewRecorder()
	handler.ServeHTTP(valid, httptest.NewRequest(http.MethodGet, "/products/get?limit=12&sort=DESC", nil))
	if valid.Code != http.StatusOK || repository.listCalls != 1 ||
		repository.listLimit != 12 || repository.listSort != "desc" {
		t.Fatalf("status=%d calls=%d limit=%d sort=%q", valid.Code, repository.listCalls, repository.listLimit, repository.listSort)
	}
}

func TestDecodeRejectsTrailingJSON(t *testing.T) {
	repository := &fakeProductRepository{}
	request := newJSONRequest(http.MethodPost, "/products/create",
		`{"data":{"product":{"name":"oat milk","brand":"Freshify","barcode":"00123"}}} {}`,
	)
	response := httptest.NewRecorder()

	newTestMux(repository).ServeHTTP(response, request)

	if response.Code != http.StatusBadRequest || repository.createCalls != 0 {
		t.Fatalf("status=%d create calls=%d", response.Code, repository.createCalls)
	}
}

func TestDecodeRequiresJSONContentType(t *testing.T) {
	repository := &fakeProductRepository{}
	request := httptest.NewRequest(http.MethodPost, "/products/create", bytes.NewBufferString(
		`{"data":{"product":{"name":"oat milk","brand":"Freshify","barcode":"00123"}}}`,
	))
	request.Header.Set("Content-Type", "text/plain")
	response := httptest.NewRecorder()

	newTestMux(repository).ServeHTTP(response, request)

	if response.Code != http.StatusUnsupportedMediaType || repository.createCalls != 0 {
		t.Fatalf("status=%d create calls=%d", response.Code, repository.createCalls)
	}
}
