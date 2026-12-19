FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates wget \
 && mkdir -p /uploads/manos /uploads/referencias /uploads/resultados /uploads/comprobantes
COPY --from=build /out/server /usr/local/bin/server
EXPOSE 8082
CMD ["server"]
