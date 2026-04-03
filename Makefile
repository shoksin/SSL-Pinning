.PHONY: certs prepare server client test run-server-a run-server-b

certs:
	./scripts/gen-certs.sh
	mkdir -p cmd/client/pinned
	cp certs/server-a.pem cmd/client/pinned/server-a.pem

prepare: certs

server:
	go build -o bin/server ./cmd/server

client:
	go build -o bin/client ./cmd/client

test:
	go test ./...

run-server-a:
	go run ./cmd/server -addr :8443 -cert a

run-server-b:
	go run ./cmd/server -addr :8443 -cert b
