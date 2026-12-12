package application

import (
	"github.com/wzhqwq/vrcft-go/internal/processing"
	"github.com/wzhqwq/vrcft-go/internal/tracking"
)

const previewIntervalNS int64 = 100_000_000

// ProcessingChannelSample contains one channel's input and processed values.
// Invalid values must not be displayed as numeric zero by the frontend.
type ProcessingChannelSample struct {
	Channel      processing.ChannelID `json:"channel"`
	Input        float32              `json:"input"`
	InputValid   bool                 `json:"inputValid"`
	Applied      float32              `json:"applied"`
	AppliedValid bool                 `json:"appliedValid"`
	Draft        float32              `json:"draft"`
	DraftValid   bool                 `json:"draftValid"`
}

// ProcessingSnapshot is a bounded, latest-only frame projection for the UI.
type ProcessingSnapshot struct {
	Generation uint64                    `json:"generation"`
	Revision   uint64                    `json:"revision"`
	AtNS       int64                     `json:"atNS"`
	Warmup     bool                      `json:"warmup"`
	Channels   []ProcessingChannelSample `json:"channels"`
}

type processingPreviewSink struct {
	output     chan ProcessingSnapshot
	draft      *processing.Pipeline
	hasSample  bool
	lastEmitNS int64
}

func (c *coordinator) publishProcessingPreview(frame tracking.MergedFrame, applied processing.CanonicalFrame, nowNS int64) {
	for id, sink := range c.previewSinks {
		description, ok := c.consumers.items[id]
		if !ok {
			continue
		}
		var draft processing.CanonicalFrame
		if sink.draft != nil {
			var err error
			draft, err = sink.draft.ProcessAt(frame, nowNS)
			if err != nil {
				continue
			}
		}
		if sink.hasSample && nowNS-sink.lastEmitNS < previewIntervalNS {
			continue
		}
		sample := ProcessingSnapshot{
			Generation: frame.Generation, Revision: frame.Sequence, AtNS: nowNS,
			Warmup: !sink.hasSample,
			Channels: make([]ProcessingChannelSample, 0, len(description.Channels)),
		}
		for _, channel := range description.Channels {
			value := ProcessingChannelSample{Channel: channel}
			value.Input, value.InputValid = processing.ChannelValue(frame.Eye, frame.Expressions, channel)
			value.Applied, value.AppliedValid = processing.ChannelValue(applied.Eye, applied.Expressions, channel)
			if sink.draft != nil {
				value.Draft, value.DraftValid = processing.ChannelValue(draft.Eye, draft.Expressions, channel)
			}
			sample.Channels = append(sample.Channels, value)
		}
		offerProcessingSnapshot(sink.output, sample)
		sink.hasSample = true
		sink.lastEmitNS = nowNS
	}
}

func offerProcessingSnapshot(output chan ProcessingSnapshot, sample ProcessingSnapshot) {
	select {
	case output <- sample:
	default:
		select {
		case <-output:
		default:
		}
		output <- sample
	}
}
