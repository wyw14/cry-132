FROM golang:1.26.2
WORKDIR /workspace
ENV GOPROXY=off GOSUMDB=off GOFLAGS=-mod=vendor
COPY go.mod go.sum ./
COPY vendor ./vendor
COPY cmd ./cmd
COPY internal ./internal
RUN go build -mod=vendor -o /usr/local/bin/fibertower ./cmd/fibertower
CMD ["/usr/local/bin/fibertower"]
