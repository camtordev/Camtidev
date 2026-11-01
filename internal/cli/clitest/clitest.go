package clitest

import (
	"bytes"
	"context"

	"github.com/camtordev/camtidev/internal/cli"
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

// GeneratorStub is a cli.Generator that records its requests, emits the configured events and
// returns a fixed result or error.
type GeneratorStub struct {
	Result   cli.GenerateResult
	Err      error
	Events   []pipeline.Event
	Requests []cli.GenerateRequest
}

// Generate records req, emits the events to req.Events and returns the configured result or error.
func (g *GeneratorStub) Generate(_ context.Context, req cli.GenerateRequest) (cli.GenerateResult, error) {
	g.Requests = append(g.Requests, req)
	for _, ev := range g.Events {
		if req.Events != nil {
			req.Events.Emit(ev)
		}
	}
	return g.Result, g.Err
}
