// Package otel traces ant's statements with OpenTelemetry. It is a module of its
// own, so that ant itself has no such dependency.
//
//	db, err := ant.Open[AppDB](ctx, mysql.Dialect, dsn,
//		ant.WithInterceptor(otel.New(tracer, otel.WithDialect(mysql.Dialect))))
//
// Each statement becomes a span under the caller's, named after the kind of
// statement, with its SQL in db.query.text. Values are never recorded, and a
// failed span carries SafeErrorText rather than the driver's raw message,
// which can quote a bound value; WithErrorValues opts into the full text.
package otel

import (
	"context"

	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect"
	"github.com/skudra-go/ant/metrics"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

type spanKey struct{}

// safeError is the value-free error recorded on a span. Its stable named type
// keeps the exception event's type useful instead of the generic
// errors.errorString, while its text is ant.SafeErrorText and cannot carry a
// bound value quoted by the driver.
type safeError struct{ text string }

func (e safeError) Error() string { return e.text }

// Tracer is an ant.Interceptor that starts a span per statement.
type Tracer struct {
	tracer      trace.Tracer
	system      string
	errorValues bool
}

// New returns an interceptor for tracer. Spans say db.system is postgresql
// unless an option names the database.
func New(tracer trace.Tracer, options ...Option) *Tracer {
	t := &Tracer{tracer: tracer, system: "postgresql"}

	for _, o := range options {
		o(t)
	}

	return t
}

// Option configures a Tracer.
type Option func(*Tracer)

// WithDialect sets db.system from the dialect the context uses, in
// OpenTelemetry's spelling: postgresql, mysql, mariadb, sqlite, or mssql. A
// dialect ant does not ship gives its own name, and a nil one changes nothing.
//
//	otel.New(tracer, otel.WithDialect(mysql.Dialect))
func WithDialect(d dialect.Dialect) Option {
	return func(t *Tracer) {
		if d == nil {
			return
		}

		name := d.Name()
		if system, ok := systems[name]; ok {
			name = system
		}

		t.system = name
	}
}

// WithSystem sets db.system as given.
func WithSystem(system string) Option { return func(t *Tracer) { t.system = system } }

// WithErrorValues records the driver's full error text in the span status and
// exception event. By default the span gets only ant.SafeErrorText, because a
// driver message can quote a bound value (a duplicate key or a bad value) and
// leak a sensitive column. Enable this only when the tracing backend is
// trusted to hold that data.
func WithErrorValues() Option { return func(t *Tracer) { t.errorValues = true } }

// systems maps ant's dialect names to OpenTelemetry's db.system values.
var systems = map[string]string{
	"postgres":  "postgresql",
	"mysql":     "mysql",
	"mariadb":   "mariadb",
	"sqlite":    "sqlite",
	"sqlserver": "mssql",
}

// Before implements ant.Interceptor.
func (t *Tracer) Before(ctx context.Context, s *ant.Statement) (context.Context, error) {
	name := metrics.Operation(s.SQL)
	ctx, span := t.tracer.Start(
		ctx,
		"db."+name,
		trace.WithSpanKind(trace.SpanKindClient),
		trace.WithAttributes(
			attribute.String("db.system", t.system),
			attribute.String("db.query.text", s.SQL),
		),
	)

	return context.WithValue(ctx, spanKey{}, span), nil
}

// After implements ant.Interceptor.
func (t *Tracer) After(ctx context.Context, _ *ant.Statement, o ant.Outcome) {
	span, ok := ctx.Value(spanKey{}).(trace.Span)
	if !ok {
		return
	}

	if o.Err != nil {
		if t.errorValues {
			span.RecordError(o.Err)
			span.SetStatus(codes.Error, o.Err.Error())
		} else {
			// The raw driver text can quote bound values, so record the
			// value-free classification instead of o.Err directly.
			safe := ant.SafeErrorText(o.Err)
			span.RecordError(safeError{text: safe})
			span.SetStatus(codes.Error, safe)
		}
	}

	span.End()
}
