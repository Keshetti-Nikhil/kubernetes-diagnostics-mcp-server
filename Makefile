.PHONY: build test vet fmt bench serve pdf clean
build: ; go build -o bin/k8sdiag ./cmd/k8sdiag
test: ; go test ./...
vet: ; go vet ./...
fmt: ; gofmt -w .
bench: build ; ./bin/k8sdiag bench --out runs/latest
serve: build ; ./bin/k8sdiag serve
pdf:
	cd docs/_report && pandoc research_report.md -o ../research_report.pdf \
	    --pdf-engine=typst --toc --toc-depth=2 --number-sections --resource-path=.:../..
clean: ; rm -rf bin runs
