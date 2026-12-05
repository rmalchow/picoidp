package server

import (
	"context"
	"log/slog"
)

// Handler adds the request id of the record's context, when there is one, to every record.
// Install it once, around the process's handler: every …Context log call made while serving a
// request then carries request_id.
type Handler struct{ slog.Handler }

// Handle adds request_id and passes the record on.
func (h Handler) Handle(ctx context.Context, r slog.Record) error {
	if id := RequestID(ctx); id != "" {
		r.AddAttrs(slog.String("request_id", id))
	}
	return h.Handler.Handle(ctx, r)
}

// WithAttrs keeps the wrapper around the derived handler.
func (h Handler) WithAttrs(a []slog.Attr) slog.Handler { return Handler{h.Handler.WithAttrs(a)} }

// WithGroup keeps the wrapper around the derived handler.
func (h Handler) WithGroup(name string) slog.Handler { return Handler{h.Handler.WithGroup(name)} }
