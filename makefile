.DEFAULT_GOAL := build-exporter

start-exporter:
	PIHOLE_URL=http://localhost:8080 \
	PIHOLE_PASSWORD=password \
	go run ./cmd/exporter

build-exporter:
	go build ./cmd/exporter

DOCKER_USERNAME ?= szpaczyn
IMAGE_NAME ?= pihole-exporter
IMAGE_TAG ?= dev
PLATFORMS ?= linux/amd64,linux/arm64
BUILD_BY ?= shpaq

docker-build-exporter:
	docker buildx build \
		--file Dockerfile \
		--build-arg VERSION=$(IMAGE_TAG) \
		--label=build-by=$(BUILD_BY) \
		--platform $(PLATFORMS) \
		-t $(DOCKER_USERNAME)/$(IMAGE_NAME):$(IMAGE_TAG) \
		-t $(DOCKER_USERNAME)/$(IMAGE_NAME):latest \
		.

docker-push-exporter:
	docker buildx build \
		--file Dockerfile \
		--build-arg VERSION=$(IMAGE_TAG) \
		--label=build-by=$(BUILD_BY) \
		--push \
		--platform $(PLATFORMS) \
		-t $(DOCKER_USERNAME)/$(IMAGE_NAME):$(IMAGE_TAG) \
		-t $(DOCKER_USERNAME)/$(IMAGE_NAME):latest \
		.

docker-build-push-exporter: docker-push-exporter

fmt:
	gofmt -w .

vet:
	go vet ./...

test:
	go test ./... -race
