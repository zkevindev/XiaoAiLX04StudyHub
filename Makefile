.PHONY: run test build-server build-web build-mac build-linux-amd64 build-linux-arm64 build-all build-apk build-apk-with-wake-model deploy-apk deploy-server publish-ota

run:
	cd server && DATA_DIR=../data MUSIC_DIR=../data/music go run ./cmd/studyhub

test:
	cd server && go test ./...

build-server: build-web
	cd server && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../dist/studyhub ./cmd/studyhub

build-mac:
	cd server && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o ../dist/studyhub-darwin-arm64 ./cmd/studyhub

build-linux-amd64:
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o ../dist/studyhub-linux-amd64 ./cmd/studyhub

build-linux-arm64:
	cd server && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o ../dist/studyhub-linux-arm64 ./cmd/studyhub

build-web:
	mkdir -p dist/web
	cp -R server/web/. dist/web/

build-all: build-mac build-linux-amd64 build-linux-arm64 build-web

build-apk:
	./android/build.sh

build-apk-with-wake-model:
	./android/build.sh --with-wake-model

deploy-apk:
	./scripts/deploy_apk.sh

deploy-server:
	python3 ./scripts/deploy_server.py

publish-ota:
	python3 ./scripts/publish_ota.py
