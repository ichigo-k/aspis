// This file only keeps the website out of the aspis Go module, so
// `go vet ./...` and `go test ./...` skip node_modules (some npm packages
// ship .go files). There is no Go code here.
module aspis-site

go 1.26.0
