.PHONY: up down proto test test-race

up:
	docker compose up -d --wait

# -v means remove named volumes also
down:
	docker compose down -v

proto:
	buf lint
	buf generate

test:
	go test ./...

test-race:
	go test -race ./...

# % expands to name like run-monitor and $* fills it like go build -o bin/monitor ./cmd/monitor
# why go build and exec, why not run? build is more production ready and run makes temp throwaway binary
# When make run go run it runs it as child shell while exec makes shell as binary shell, so ctrl+c goes directly to bin wherewas in case of run it goes to child shell.
# it very important to have clean shutdown.
run-%:
	go build -o ./bin/$*.exe ./cmd/$*
	exec ./bin/$*.exe