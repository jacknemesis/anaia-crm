# Anaia — tareas comunes. El frontend se compila con esbuild desde Go (sin Node).
GOMODCACHE ?= /Volumes/SDD/Cache/gomod
GOCACHE ?= /Volumes/SDD/Cache/gobuild
export GOMODCACHE GOCACHE

.PHONY: web build run test db docker

web:            ## Compila web/src a web/dist
	go run ./tools/buildweb

build: web      ## Binario en bin/anaia
	go build -o bin/anaia ./cmd/anaia

test:
	go vet ./... && go test ./...

db:             ## MySQL local en .data/ (dentro del proyecto)
	./scripts/dev-mysql.sh

run: build      ## Servidor local contra la MySQL de `make db`
	ANAIA_DB_DSN='anaia:anaia@tcp(127.0.0.1:3307)/anaia' ANAIA_PIN_INICIAL=$${ANAIA_PIN_INICIAL:-2580} \
	ANAIA_UPLOADS=.data/comprobantes ANAIA_ADDR=:8087 ./bin/anaia

docker:
	docker compose -f deploy/docker-compose.yml --env-file .env up -d --build
