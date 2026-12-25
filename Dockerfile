# syntax=docker/dockerfile:1

FROM node:24-alpine AS frontend
WORKDIR /src/frontend
COPY frontend/package.json frontend/package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY frontend/ ./
RUN npm run build

FROM golang:1.26-alpine AS build
ARG VERSION=1.0.0
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=frontend /src/internal/web/dist ./internal/web/dist
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath \
    -ldflags "-s -w -X github.com/staff-rf154/telemt-ui/internal/version.Version=${VERSION}" \
    -o /out/telemt-ui ./cmd/telemt-ui

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=build /out/telemt-ui /telemt-ui
COPY assets/geoip/ /usr/share/telemt-ui/geoip/
USER nonroot:nonroot
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 CMD ["/telemt-ui", "healthcheck"]
ENTRYPOINT ["/telemt-ui"]
CMD ["serve"]
