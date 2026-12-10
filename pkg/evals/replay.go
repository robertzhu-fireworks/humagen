package evals

import "github.com/urmzd/humagen-sdk/orchestration/evaltrace"

type Trace = evaltrace.Trace
type ToolResult = evaltrace.ToolResult
type Replay = evaltrace.Replay

func NewReplay(t Trace) (*Replay, error) { return evaltrace.NewReplay(t) }
