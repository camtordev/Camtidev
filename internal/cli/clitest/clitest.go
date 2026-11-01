package clitest

import (
	"bytes"
	"context"

	"github.com/camtordev/camtidev/internal/pipeline"
	"github.com/camtordev/camtidev/internal/telemetry"
)

// StatusStub is a cli.StatusSource that returns a fixed run status or error.
type StatusStub struct {
	Run pipeline.RunStatus
	Err error
}

// Status returns the configured run status or error.
func (s StatusStub) Status(_ context.Context) (pipeline.RunStatus, error) {
	return s.Run, s.Err
}

// CostStub is a cli.CostSource that returns a fixed report or error.
type CostStub struct {
	Report telemetry.CostReport
	Err    error
}

// Cost returns the configured report or error.
func (s CostStub) Cost(_ context.Context) (telemetry.CostReport, error) {
	return s.Report, s.Err
}

// Terminal is a simulated terminal: a buffer plus whether it behaves as interactive.
type Terminal struct {
	bytes.Buffer
	// Interactive simulates a TTY when true.
	Interactive bool
}
