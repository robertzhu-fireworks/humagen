package evals

import evaltrace "github.com/urmzd/humagen-sdk/eval/trace"

type Trace = evaltrace.Trace
type ToolResult = evaltrace.ToolResult
type Replay = evaltrace.Replay

func NewReplay(t Trace) (*Replay, error) { return evaltrace.NewReplay(t) }
