FROM golang:1.24 AS build
WORKDIR /src
COPY api/go.mod api/go.sum ./
RUN go mod download
COPY api/ ./
RUN CGO_ENABLED=0 go build -o /brindle .

FROM gcr.io/distroless/static-debian12
WORKDIR /tmp
COPY --from=build /brindle /brindle
ENV PORT=8080
ENV BRINDLE_DB=file:/tmp/brindle.db?cache=shared
EXPOSE 8080
ENTRYPOINT ["/brindle"]
