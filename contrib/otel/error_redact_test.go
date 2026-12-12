package otel

import (
	"context"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/skudra-go/ant"
)

type statefulDriverError struct {
	message string
	state   string
}

func (e *statefulDriverError) Error() string    { return e.message }
func (e *statefulDriverError) SQLState() string { return e.state }

const leakyDupMessage = "Error 1062 (23000): Duplicate entry 'ana@example.com' for key 'customers.email'"

func TestAfterKeepsDriverErrorValuesOutOfSpanByDefault(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	tracer := New(provider.Tracer("test"))

	statement := &ant.Statement{SQL: "INSERT INTO customers (email) VALUES (?)"}

	ctx, err := tracer.Before(context.Background(), statement)
	if err != nil {
		t.Fatal(err)
	}

	tracer.After(
		ctx,
		statement,
		ant.Outcome{Err: &statefulDriverError{message: leakyDupMessage, state: "23505"}},
	)

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans: %d", len(spans))
	}

	span := spans[0]
	if strings.Contains(span.Status().Description, "ana@example.com") {
		t.Fatalf("status description leaks the value: %q", span.Status().Description)
	}

	if !strings.Contains(span.Status().Description, "23505") {
		t.Fatalf(
			"status description should keep the value-free SQLSTATE: %q",
			span.Status().Description,
		)
	}

	var sawExceptionType bool

	for _, event := range span.Events() {
		for _, attr := range event.Attributes {
			if strings.Contains(attr.Value.Emit(), "ana@example.com") {
				t.Fatalf(
					"span event %q leaks the value in %s=%s",
					event.Name,
					attr.Key,
					attr.Value.Emit(),
				)
			}

			if attr.Key == "exception.type" && strings.Contains(attr.Value.Emit(), "safeError") {
				sawExceptionType = true
			}
		}
	}

	if !sawExceptionType {
		t.Fatalf("exception event should carry the stable safeError type: %+v", span.Events())
	}
}

func TestAfterWithErrorValuesKeepsFullText(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	tracer := New(provider.Tracer("test"), WithErrorValues())

	statement := &ant.Statement{SQL: "INSERT INTO customers (email) VALUES (?)"}

	ctx, err := tracer.Before(context.Background(), statement)
	if err != nil {
		t.Fatal(err)
	}

	tracer.After(
		ctx,
		statement,
		ant.Outcome{Err: &statefulDriverError{message: leakyDupMessage, state: "23505"}},
	)

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans: %d", len(spans))
	}

	if !strings.Contains(spans[0].Status().Description, "ana@example.com") {
		t.Fatalf(
			"WithErrorValues should keep the full driver text: %q",
			spans[0].Status().Description,
		)
	}
}
