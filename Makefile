GO ?= go
.PHONY: run test vet fmt integration
run:
	docker compose up --build
fmt:
	$(GO) fmt ./...
test:
	$(GO) test -race ./...
vet:
	$(GO) vet ./...
integration:
	$(GO) test -race -count=1 ./internal/learning -run Integration

.PHONY: neural-test neural-train postman-live
neural-test:
	python3 -m unittest neural.test_neural -v
neural-train:
	python3 -m neural.train --synthetic --output /tmp/odyss-lstm-demo.pt
postman-live:
	python3 scripts/build_live_postman.py
