package middleware

import (
	"context"
	"fmt"
	"io"

	einomodel "github.com/Arnoedxd/Arnoex/internal/einoruntime/model"
	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// Each call owns one active source. A successful open isn't a successful
// generation: some providers defer even HTTP status errors until Recv.
func (r *reactive413Model) openReactiveStream(parent context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	ctx, cancel := context.WithCancel(parent)
	input = append([]*schema.Message(nil), input...)
	opts = append([]model.Option(nil), opts...)
	var source *schema.StreamReader[*schema.Message]
	var compacted []*schema.Message
	closeSource := func() {
		if source != nil {
			source.Close()
			source = nil
		}
	}
	open := func(messages []*schema.Message) error {
		var err error
		source, err = r.inner.Stream(ctx, messages, opts...)
		if err != nil {
			closeSource()
			return err
		}
		if source == nil {
			return fmt.Errorf("model Stream returned a nil reader")
		}
		return nil
	}
	delivered := false
	recoverStream := func(cause error) error {
		if compacted != nil {
			r.mw.recordFailure()
			return cause
		}
		if delivered || ctx.Err() != nil || !einomodel.IsPromptTooLongError(cause) || !r.mw.canAttempt() {
			return cause
		}
		var err error
		compacted, err = r.mw.emergencyCompact(ctx, input)
		if err != nil {
			r.mw.recordFailure()
			return fmt.Errorf("%w (emergency compaction failed: %v)", cause, err)
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = open(compacted); err != nil {
			r.mw.recordFailure()
		}
		return err
	}
	if err := open(input); err != nil {
		if err = recoverStream(err); err != nil {
			cancel()
			return nil, err
		}
	}

	// A token starts exactly one downstream Recv. A plain forwarding pipe
	// would read ahead to EOF after the final chunk even if the caller closed
	// instead of draining it. Between reads the token sender owns source and
	// observes Close through Send; during a read only convert touches source.
	tokens, writer := schema.Pipe[struct{}](0)
	finished := make(chan bool, 1)
	go func() {
		defer writer.Close()
		defer cancel()
		defer closeSource()
		for !writer.Send(struct{}{}, nil) {
			if <-finished {
				return
			}
		}
	}()
	return schema.StreamReaderWithConvert(tokens, func(struct{}) (msg *schema.Message, err error) {
		defer func() { finished <- err != nil }()
		for {
			if err = ctx.Err(); err != nil {
				closeSource()
				return nil, err
			}
			msg, err = source.Recv()
			if ctx.Err() != nil {
				closeSource()
				return nil, ctx.Err()
			}
			if err == nil {
				delivered = delivered || msg != nil
				return msg, nil
			}
			closeSource()
			if err == io.EOF {
				r.mw.resetFailures()
				if compacted != nil {
					r.mw.recordCompacted(input, compacted)
				}
				return nil, io.EOF
			}
			if err = recoverStream(err); err != nil {
				return nil, err
			}
		}
	}), nil
}
