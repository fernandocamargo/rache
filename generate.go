// Package notes declares the build stages for the rache service.
package rache

//go:generate go tool mtc -schema store
//go:generate go tool sqlc generate -f store/sqlc.yaml
//go:generate go tool mtc -tables store
//go:generate go tool mtc
