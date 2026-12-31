package app

import (
	"context"

	"local-tools/internal/docker/out/mac"
)

type MacUsage = mac.Usage

// ReadMacUsage tells what the whole Mac uses, with or without Docker running.
func ReadMacUsage(ctx context.Context) (MacUsage, error) { return mac.Read(ctx) }
