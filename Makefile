.PHONY: ksef tests tests-race
ksef:
	go build -o ksef cmd/ksef/main.go

tests:
	go test ./...

tests-race:
	go test -race -count=1 ./...