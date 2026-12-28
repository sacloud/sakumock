# The portal specs are stored as published (sakumock follows the portal).
OPENAPI_URL := https://manual.sakura.ad.jp/api/cloud/portal/openapis/database-suite-mysql-api.yaml

.PHONY: clean test openapi generate

sakumock-database-suite-mysql: ../go.* *.go cmd/sakumock-database-suite-mysql/*.go
	go build -o $@ ./cmd/sakumock-database-suite-mysql

clean:
	rm -rf sakumock-database-suite-mysql dist/

test:
	go test -v ./...

install:
	go install github.com/sacloud/sakumock/databasesuitemysql/cmd/sakumock-database-suite-mysql

openapi:
	mkdir -p openapi
	curl -fsSL -o openapi/openapi.yaml.tmp $(OPENAPI_URL) || { rm -f openapi/openapi.yaml.tmp; exit 1; }
	mv openapi/openapi.yaml.tmp openapi/openapi.yaml
	@echo "Fetched the portal spec(s)"
	$(MAKE) generate

generate:
	go generate .
