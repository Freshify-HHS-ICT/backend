# backend
Server for freshify in go



# Q&A with the server in json.


## /products

All the routes on the server with products. All routes beneath must use the prefix /products to target the products. Duh.

### -> POST /create

#### Q (example):

Omit id in the question to the server because the database creates it automatically and sends it back.

```json
{
  "data": {
    "product": {
      "name": "...",
      "brand": "...",
      "barcode": "01010101010"
    }
  }
}
```

#### A (example): 
```json
{
  "status": 200,
  "success": true,
  "message": "Product sucessfuly created",
  "data": {
    "product": {
      "id": "8491f265-def5-4e11-babf-2f7a268f9576",
      "name": "...",
      "brand": "...",
      ...
    }
  }
}
```

### -> DELETE /products/delete/{product_id}

No body is needed. The product ID is supplied in the URL.

#### A (example): 
```json
{
  "status": 200,
  "success": true,
  "message": "Product sucessfuly deleted",
  "data": {
    "product": {
      "id": "8491f265-def5-4e11-babf-2f7a268f9576",
    }
  }
}
```

### -> PATCH /edit 

Almost the same as /create but with the id in place this time. 
If a product already exists and /create is used and it has the same normalized brand and product name or barcode, it will not update with the new payload. This will only happen when you use /edit with the PATCH HTTP method and with the edit flag turned to true.

#### A (example): 
```json
{
  "data": {
    "edit": true,
    "product": {
      "id": "8491f265-def5-4e11-babf-2f7a268f9576", # UUID will never be overwritten.
      "name": "...",
      "brand": "...",
      "barcode": "01010101010"
    }
  }
}
```

#### Q (example): 

Returns the product with the updates fields.

```json
{
  "data": {
    "product": {
      "id": "8491f265-def5-4e11-babf-2f7a268f9576", # Returns uuid
      "name": "...", 
      "brand": "...",
      "barcode": "01010101010"
    }
  }
}
```

### -> GET /products/get

There are 2 routes for getting products. Which one you should use depends on if you need all products with some filter listed or a singular product by their UUID. It's not needed to use a body for fetching products. Use the url again like with DELETE. For all products with filters this is:
```curl
GET https://url.com/products/get?limit=10&sort=asc
```

#### A (example): 
```json
{
  "data": {
    "products": {
      {
        "id": "8491f265-def5-4e11-babf-2f7a268f9576", # Returns uuid
        "name": "...", 
        "brand": "...",
        "barcode": "01010101010",
        ...
      },
      {
        "id": "another uuid", 
        "name": "...", 
        "brand": "...",
        "barcode": "...",
        ...
      }
    }
  }
}
```

When fetching a single product by barcode or UUID use the following:

```curl
GET https://url.com/products/get/{uuid-or-barcode}
```

The server will figure out if you parsed an UUID or barcode automatically and returns the following:

#### A (example): 
```json
{
  "status": 200,
  "success": true,
  "message": "Product sucessfuly fetched",
  "data": {
    "product": {
      "id": "8491f265-def5-4e11-babf-2f7a268f9576", # Returns UUID
      "name": "...",
      "brand": "...",
      ...
    }
  }
}
```

`sort` orders the collection by product name and accepts `asc` or `desc`.
The default limit is 50; accepted limits are 1 through 100. Creating a
duplicate normalized brand/name or barcode returns HTTP 409 without changing
the existing product. Editing requires `"edit": true` and a valid product UUID.

## Running locally

Copy `.env.example` to `.env`, then start the full stack with
`docker compose -f infra/docker-compose.yml up --build`. The API listens at
`http://localhost:8079`. PostgreSQL is not published to the host; the backend
connects to it over a dedicated internal Compose network that only the backend
and PostgreSQL join. The API is published separately on localhost. Compose
waits for PostgreSQL to become healthy before starting the API. The database
schema is created on first startup and checked by the backend on every startup.
The local Compose password is for development only; configure credentials
through environment variables in other environments.

## Security

The API allows browser requests from `https://freshify-hhs-ict.github.io`.
Browsers send an origin as scheme and host only, so `/scanner` cannot be
restricted separately by CORS. The default limiter allows 120 requests per
minute per client IP with a burst of 20; limits and the bounded client table
are configurable with the `RATE_LIMIT_*` variables. The limiter intentionally
uses the network peer address and does not trust `X-Forwarded-For`.

The server also limits request sizes, requires JSON for write requests, sets
security response headers, and uses bounded HTTP timeouts. CORS is not
authentication: the API still accepts direct HTTP clients. Add authentication
before exposing write routes beyond a trusted environment, and terminate TLS
at a trusted reverse proxy for public deployment.
