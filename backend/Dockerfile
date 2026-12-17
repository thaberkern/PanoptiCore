# syntax=docker/dockerfile:1.4

FROM golang:1.26-alpine AS build
ENV CGO_ENABLED=0
WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN go build -ldflags="-w -s" -o /app/panopticore-api ./cmd/panopticore-api

FROM gcr.io/distroless/static-debian12:nonroot AS prd
COPY --from=build /app/panopticore-api /panopticore-api
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/panopticore-api"]
