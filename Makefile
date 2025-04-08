IMAGE_NAME=runtime-policy-operator
TAG=1.0

clean-build: clean build

build:
	docker build -t $(IMAGE_NAME):$(TAG) .

push:
	docker push $(IMAGE_NAME):$(TAG)

clean:
	docker image rm $(IMAGE_NAME):$(TAG)

.PHONY: clean build