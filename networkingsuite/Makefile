# The portal specs are stored as published (sakumock follows the portal).
OPENAPI_URL := https://manual.sakura.ad.jp/api/cloud/portal/openapis/networking-suite-api.yaml
SEG_OPENAPI_URL := https://manual.sakura.ad.jp/api/cloud/portal/openapis/networking-suite-seg-api.yaml

.PHONY: clean test openapi generate

sakumock-networkingsuite: ../go.* *.go cmd/sakumock-networkingsuite/*.go
	go build -o $@ ./cmd/sakumock-networkingsuite

clean:
	rm -rf sakumock-networkingsuite dist/

test:
	go test -v ./...

install:
	go install github.com/sacloud/sakumock/networkingsuite/cmd/sakumock-networkingsuite

openapi:
	mkdir -p openapi
	curl -fsSL -o openapi/openapi.yaml.tmp $(OPENAPI_URL) || { rm -f openapi/openapi.yaml.tmp; exit 1; }
	mv openapi/openapi.yaml.tmp openapi/openapi.yaml
	curl -fsSL -o openapi/seg.yaml.tmp $(SEG_OPENAPI_URL) || { rm -f openapi/seg.yaml.tmp; exit 1; }
	mv openapi/seg.yaml.tmp openapi/seg.yaml
	@echo "Fetched the portal spec(s)"
	$(MAKE) generate

generate:
	go generate .
