// Package gen holds the client oapi-codegen derives from api/openapi.yaml for the Terraform provider (R-TFP-001,
// Q-TFP-4): the request and response models and the client of the operations cfg.yaml names. The provider sends every
// request through one doer of its own (internal/tfprovider), which adds the token, the retries and the epoch. Run
// `go generate ./internal/tfprovider/...`; the output is committed and never edited.
package gen

//go:generate go tool oapi-codegen -config cfg.yaml ../../../api/openapi.yaml
