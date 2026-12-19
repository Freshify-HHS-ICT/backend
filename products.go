package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/MonkyMars/gecho"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	defaultProductLimit    = 50
	maxProductLimit        = 100
	maxProductNameBytes    = 200
	maxProductBrandBytes   = 100
	maxProductBarcodeBytes = 128
)

var (
	errProductNotFound = errors.New("product not found")
	errProductExists   = errors.New("product already exists")
	uuidPattern        = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[1-8][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
)

type Product struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Brand   string `json:"brand"`
	Barcode string `json:"barcode"`
}

type sqlDatabase interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type productRepository interface {
	Create(context.Context, Product) (Product, error)
	Get(context.Context, string, bool) (Product, error)
	List(context.Context, int, string) ([]Product, error)
	Update(context.Context, Product) (Product, error)
	Delete(context.Context, string) error
}

type productStore struct {
	db sqlDatabase
}

func newProductStore(db sqlDatabase) productRepository {
	return &productStore{db: db}
}

func (s *productStore) Create(ctx context.Context, product Product) (Product, error) {
	query := `
		INSERT INTO products (name, brand, barcode)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING
		RETURNING id::text, name, brand, barcode`
	created, err := scanProduct(s.db.QueryRow(ctx, query, product.Name, product.Brand, product.Barcode))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, errProductExists
	}
	if err != nil {
		return Product{}, fmt.Errorf("insert product: %w", err)
	}
	return created, nil
}

func (s *productStore) Get(ctx context.Context, identifier string, isUUID bool) (Product, error) {
	column := "barcode"
	if isUUID {
		column = "id"
	}
	query := fmt.Sprintf(
		"SELECT id::text, name, brand, barcode FROM products WHERE %s = $1",
		column,
	)
	product, err := scanProduct(s.db.QueryRow(ctx, query, identifier))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, errProductNotFound
	}
	if err != nil {
		return Product{}, fmt.Errorf("fetch product: %w", err)
	}
	return product, nil
}

func (s *productStore) List(ctx context.Context, limit int, sort string) ([]Product, error) {
	direction := "ASC"
	if sort == "desc" {
		direction = "DESC"
	}
	query := fmt.Sprintf(
		"SELECT id::text, name, brand, barcode FROM products ORDER BY name %s, id %s LIMIT $1",
		direction, direction,
	)
	rows, err := s.db.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	products := make([]Product, 0)
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate products: %w", err)
	}
	return products, nil
}

func (s *productStore) Update(ctx context.Context, product Product) (Product, error) {
	query := `
		UPDATE products
		SET name = $2, brand = $3, barcode = $4, updated_at = now()
		WHERE id = $1
		RETURNING id::text, name, brand, barcode`
	updated, err := scanProduct(s.db.QueryRow(
		ctx, query, product.ID, product.Name, product.Brand, product.Barcode,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, errProductNotFound
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Product{}, errProductExists
		}
		return Product{}, fmt.Errorf("update product: %w", err)
	}
	return updated, nil
}

func (s *productStore) Delete(ctx context.Context, id string) error {
	result, err := s.db.Exec(ctx, "DELETE FROM products WHERE id = $1", id)
	if err != nil {
		return fmt.Errorf("delete product: %w", err)
	}
	if result.RowsAffected() == 0 {
		return errProductNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanProduct(row rowScanner) (Product, error) {
	var product Product
	err := row.Scan(&product.ID, &product.Name, &product.Brand, &product.Barcode)
	return product, err
}

type productAPI struct {
	repository productRepository
	logger     *gecho.Logger
}

func registerProductRoutes(mux *http.ServeMux, repository productRepository, logger *gecho.Logger) {
	api := &productAPI{repository: repository, logger: logger}
	mux.HandleFunc("/products/create", api.requireMethod(http.MethodPost, api.create))
	mux.HandleFunc("/products/edit", api.requireMethod(http.MethodPatch, api.edit))
	mux.HandleFunc("/products/delete/{id}", api.requireMethod(http.MethodDelete, api.delete))
	mux.HandleFunc("/products/get", api.requireMethod(http.MethodGet, api.list))
	mux.HandleFunc("/products/get/{identifier}", api.requireMethod(http.MethodGet, api.get))
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		api.send(w, gecho.NotFound(w, gecho.WithMessage("Route not found")))
	})
}

func (api *productAPI) requireMethod(method string, handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != method {
			api.send(w, gecho.MethodNotAllowed(w, gecho.WithMessage("Method not allowed")))
			return
		}
		handler(w, r)
	}
}

func (api *productAPI) create(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Data struct {
			Product Product `json:"product"`
		} `json:"data"`
	}
	if !api.decode(w, r, &request) {
		return
	}
	product, ok := api.validateProduct(w, request.Data.Product, false)
	if !ok {
		return
	}

	created, err := api.repository.Create(r.Context(), product)
	if errors.Is(err, errProductExists) {
		api.send(w, gecho.Conflict(w, gecho.WithMessage("Product already exists")))
		return
	}
	if err != nil {
		api.internalError(w, "create product", err)
		return
	}
	api.send(w, gecho.Success(w,
		gecho.WithMessage("Product successfully created"),
		gecho.WithData(map[string]any{"product": created}),
	))
}

func (api *productAPI) edit(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Data struct {
			Edit    bool    `json:"edit"`
			Product Product `json:"product"`
		} `json:"data"`
	}
	if !api.decode(w, r, &request) {
		return
	}
	if !request.Data.Edit {
		api.send(w, gecho.BadRequest(w, gecho.WithMessage("data.edit must be true")))
		return
	}
	if !uuidPattern.MatchString(request.Data.Product.ID) {
		api.send(w, gecho.BadRequest(w, gecho.WithMessage("product.id must be a valid UUID")))
		return
	}
	product, ok := api.validateProduct(w, request.Data.Product, true)
	if !ok {
		return
	}

	updated, err := api.repository.Update(r.Context(), product)
	switch {
	case errors.Is(err, errProductNotFound):
		api.send(w, gecho.NotFound(w, gecho.WithMessage("Product not found")))
	case errors.Is(err, errProductExists):
		api.send(w, gecho.Conflict(w, gecho.WithMessage("Another product has the same brand and name or barcode")))
	case err != nil:
		api.internalError(w, "edit product", err)
	default:
		api.send(w, gecho.Success(w,
			gecho.WithMessage("Product successfully edited"),
			gecho.WithData(map[string]any{"product": updated}),
		))
	}
}

func (api *productAPI) delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !uuidPattern.MatchString(id) {
		api.send(w, gecho.BadRequest(w, gecho.WithMessage("product id must be a valid UUID")))
		return
	}
	if err := api.repository.Delete(r.Context(), id); errors.Is(err, errProductNotFound) {
		api.send(w, gecho.NotFound(w, gecho.WithMessage("Product not found")))
	} else if err != nil {
		api.internalError(w, "delete product", err)
	} else {
		api.send(w, gecho.Success(w,
			gecho.WithMessage("Product successfully deleted"),
			gecho.WithData(map[string]any{"product": map[string]string{"id": id}}),
		))
	}
}

func (api *productAPI) list(w http.ResponseWriter, r *http.Request) {
	limit := defaultProductLimit
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 || parsed > maxProductLimit {
			api.send(w, gecho.BadRequest(w, gecho.WithMessage("limit must be between 1 and 100")))
			return
		}
		limit = parsed
	}
	sort := strings.ToLower(r.URL.Query().Get("sort"))
	if sort == "" {
		sort = "asc"
	}
	if sort != "asc" && sort != "desc" {
		api.send(w, gecho.BadRequest(w, gecho.WithMessage("sort must be asc or desc")))
		return
	}
	products, err := api.repository.List(r.Context(), limit, sort)
	if err != nil {
		api.internalError(w, "list products", err)
		return
	}
	api.send(w, gecho.Success(w,
		gecho.WithMessage("Products successfully fetched"),
		gecho.WithData(map[string]any{"products": products}),
	))
}

func (api *productAPI) get(w http.ResponseWriter, r *http.Request) {
	identifier := r.PathValue("identifier")
	isUUID := uuidPattern.MatchString(identifier)
	if !isUUID && strings.TrimSpace(identifier) == "" {
		api.send(w, gecho.BadRequest(w, gecho.WithMessage("product identifier is required")))
		return
	}
	product, err := api.repository.Get(r.Context(), identifier, isUUID)
	switch {
	case errors.Is(err, errProductNotFound):
		api.send(w, gecho.NotFound(w, gecho.WithMessage("Product not found")))
	case err != nil:
		api.internalError(w, "fetch product", err)
	default:
		api.send(w, gecho.Success(w,
			gecho.WithMessage("Product successfully fetched"),
			gecho.WithData(map[string]any{"product": product}),
		))
	}
}

func (api *productAPI) decode(w http.ResponseWriter, r *http.Request, destination any) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		api.send(w, gecho.BadRequest(w,
			gecho.WithStatus(http.StatusUnsupportedMediaType),
			gecho.WithMessage("Content-Type must be application/json"),
		))
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		api.send(w, gecho.BadRequest(w, gecho.WithMessage("Request body must be valid JSON")))
		return false
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		api.send(w, gecho.BadRequest(w, gecho.WithMessage("Request body must contain one JSON value")))
		return false
	}
	return true
}

func (api *productAPI) validateProduct(w http.ResponseWriter, product Product, keepID bool) (Product, bool) {
	product.Name = strings.Join(strings.Fields(product.Name), " ")
	product.Brand = strings.Join(strings.Fields(product.Brand), " ")
	product.Barcode = strings.TrimSpace(product.Barcode)
	if product.Name == "" || product.Brand == "" || product.Barcode == "" {
		api.send(w, gecho.BadRequest(w,
			gecho.WithMessage("product.name, product.brand, and product.barcode are required"),
		))
		return Product{}, false
	}
	if len(product.Name) > maxProductNameBytes || len(product.Brand) > maxProductBrandBytes ||
		len(product.Barcode) > maxProductBarcodeBytes ||
		strings.ContainsRune(product.Name, '\x00') ||
		strings.ContainsRune(product.Brand, '\x00') ||
		strings.ContainsRune(product.Barcode, '\x00') {
		api.send(w, gecho.BadRequest(w,
			gecho.WithMessage("product fields exceed supported lengths or contain invalid characters"),
		))
		return Product{}, false
	}
	if keepID {
		product.ID = strings.ToLower(product.ID)
	} else {
		product.ID = ""
	}
	return product, true
}

func (api *productAPI) internalError(w http.ResponseWriter, operation string, err error) {
	api.logger.Error(operation, gecho.Field("error", err))
	api.send(w, gecho.InternalServerError(w, gecho.WithMessage("An internal server error occurred")))
}

func (api *productAPI) send(w http.ResponseWriter, response *gecho.Response) {
	if err := response.Send(); err != nil {
		api.logger.Error("write HTTP response", gecho.Field("error", err))
	}
}
