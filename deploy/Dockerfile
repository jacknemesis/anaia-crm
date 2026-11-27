# Imagen de producción: compila la web (esbuild en Go) y el binario; corre sobre distroless.
FROM golang:1.26-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go run ./tools/buildweb && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/anaia ./cmd/anaia

# Etapa de pruebas (Jenkins: docker build --target test).
FROM build AS test
RUN go vet ./... && go test ./...

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/anaia /anaia
ENV ANAIA_ADDR=:8080 ANAIA_UPLOADS=/data/comprobantes TZ=America/Bogota
VOLUME /data
EXPOSE 8080
USER nonroot
ENTRYPOINT ["/anaia"]
