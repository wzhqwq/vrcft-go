package application

import (
	"context"
	"fmt"
)

type pipelineCommand struct {
	replacement framePipeline
	reply       chan error
}

func (c *coordinator) replacePipeline(ctx context.Context, replacement framePipeline) error {
	if ctx == nil || c.pipelineCommands == nil || replacement == nil {
		return fmt.Errorf("processing pipeline replacement is unavailable")
	}
	command := pipelineCommand{replacement: replacement, reply: make(chan error, 1)}
	select {
	case c.pipelineCommands <- command:
	case <-ctx.Done():
		return ctx.Err()
	case <-c.runDone:
		return ErrInvalidLifecycle
	}
	select {
	case err := <-command.reply:
		return err
	case <-c.runDone:
		return ErrInvalidLifecycle
	}
}
