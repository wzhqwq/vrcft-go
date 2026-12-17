package application

import (
	"context"
	"fmt"

	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/pkg/trackingmodel"
)

type consumerCommand struct {
	enabledPlugin string
	description   ConsumerDescription
	id            uint64
	remove        bool
	updateDraft   bool
	sink          *processingPreviewSink
	reply         chan consumerResult
}

type consumerResult struct {
	id  uint64
	err error
}

func (c *coordinator) registerConsumer(ctx context.Context, description ConsumerDescription) (uint64, error) {
	result, err := c.sendConsumerCommand(ctx, consumerCommand{description: description})
	return result.id, err
}

func (c *coordinator) removeConsumer(ctx context.Context, id uint64) error {
	_, err := c.sendConsumerCommand(ctx, consumerCommand{id: id, remove: true})
	return err
}

func (c *coordinator) registerPreview(ctx context.Context, description ConsumerDescription, draft *processing.Pipeline) (uint64, <-chan ProcessingSnapshot, error) {
	sink := &processingPreviewSink{output: make(chan ProcessingSnapshot, 1), draft: draft}
	result, err := c.sendConsumerCommand(ctx, consumerCommand{description: description, sink: sink})
	if err != nil {
		return 0, nil, err
	}
	return result.id, sink.output, nil
}

func (c *coordinator) updatePreviewDraft(ctx context.Context, id uint64, draft *processing.Pipeline) error {
	_, err := c.sendConsumerCommand(ctx, consumerCommand{id: id, updateDraft: true, sink: &processingPreviewSink{draft: draft}})
	return err
}

func (c *coordinator) sendConsumerCommand(ctx context.Context, command consumerCommand) (consumerResult, error) {
	if ctx == nil || c.consumerCommands == nil {
		return consumerResult{}, fmt.Errorf("consumer control is unavailable")
	}
	command.reply = make(chan consumerResult, 1)
	select {
	case c.consumerCommands <- command:
	case <-ctx.Done():
		return consumerResult{}, ctx.Err()
	case <-c.runDone:
		return consumerResult{}, ErrInvalidLifecycle
	}
	select {
	case result := <-command.reply:
		return result, result.err
	case <-c.runDone:
		return consumerResult{}, ErrInvalidLifecycle
	}
}

func (c *coordinator) handleConsumerCommand(ctx context.Context, command consumerCommand) {
	if c.consumers == nil {
		c.consumers = newConsumerRegistry()
	}
	if command.enabledPlugin != "" {
		command.reply <- consumerResult{err: c.installer.syncEnabledPlugin(ctx, c.current, c.consumers, command.enabledPlugin)}
		return
	}
	if command.updateDraft {
		if sink, ok := c.previewSinks[command.id]; ok {
			sink.draft = command.sink.draft
			sink.hasSample = false
			command.reply <- consumerResult{id: command.id}
		} else {
			command.reply <- consumerResult{err: fmt.Errorf("unknown preview consumer %d", command.id)}
		}
		return
	}
	const allCapabilities = trackingmodel.CapabilityEye | trackingmodel.CapabilityExpression | trackingmodel.CapabilityLip
	before := c.consumers.subscription(1, allCapabilities)
	var result consumerResult
	var previous ConsumerDescription
	var existed bool
	if command.remove {
		previous, existed = c.consumers.items[command.id]
		delete(c.consumers.items, command.id)
	} else {
		result.id, result.err = c.consumers.register(command.description)
	}
	if result.err == nil {
		after := c.consumers.subscription(1, allCapabilities)
		if before != after {
			result.err = c.installer.reconcileConsumers(ctx, c.current, c.consumers)
		}
		if result.err != nil {
			if command.remove && existed {
				c.consumers.items[command.id] = previous
			} else if !command.remove {
				c.consumers.remove(result.id)
			}
			if rollbackErr := c.installer.reconcileConsumers(ctx, c.current, c.consumers); rollbackErr != nil {
				c.failRuntime(fmt.Errorf("consumer reconciliation rollback: %w", rollbackErr))
			}
		} else if command.remove {
			if sink := c.previewSinks[command.id]; sink != nil {
				delete(c.previewSinks, command.id)
				close(sink.output)
			}
		} else if command.sink != nil {
			if c.previewSinks == nil {
				c.previewSinks = make(map[uint64]*processingPreviewSink)
			}
			c.previewSinks[result.id] = command.sink
		}
	}
	command.reply <- result
}
