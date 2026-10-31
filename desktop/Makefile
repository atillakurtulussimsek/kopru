DIST := ../dist
FLAGS := -trimpath -ldflags "-s -w"

all: mac linux

# macOS: Intel + Apple Silicon tek dosyada (lipo yalnız macOS'ta var)
mac:
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build $(FLAGS) -o $(DIST)/kopru-arm64 .
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build $(FLAGS) -o $(DIST)/kopru-amd64 .
	lipo -create -output $(DIST)/kopru $(DIST)/kopru-arm64 $(DIST)/kopru-amd64
	rm $(DIST)/kopru-arm64 $(DIST)/kopru-amd64

linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build $(FLAGS) -o $(DIST)/kopru-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build $(FLAGS) -o $(DIST)/kopru-linux-arm64 .

test:
	go test ./...

.PHONY: all mac linux test
