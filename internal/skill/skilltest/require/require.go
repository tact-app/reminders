// Package require holds the assertions of package assert that stop the test
// when they fail.
package require

import (
	"testing"

	"go.octolab.org/tact/reminders/internal/skill/skilltest/assert"
)

// NoError stops the test unless err is nil.
func NoError(t testing.TB, err error, msgAndArgs ...any) {
	t.Helper()
	if !assert.NoError(t, err, msgAndArgs...) {
		t.FailNow()
	}
}

// True stops the test unless value holds.
func True(t testing.TB, value bool, msgAndArgs ...any) {
	t.Helper()
	if !assert.True(t, value, msgAndArgs...) {
		t.FailNow()
	}
}

// Len stops the test unless v has length elements.
func Len(t testing.TB, v any, length int, msgAndArgs ...any) {
	t.Helper()
	if !assert.Len(t, v, length, msgAndArgs...) {
		t.FailNow()
	}
}

// NotEmpty stops the test when v is empty.
func NotEmpty(t testing.TB, v any, msgAndArgs ...any) {
	t.Helper()
	if !assert.NotEmpty(t, v, msgAndArgs...) {
		t.FailNow()
	}
}

// NotNil stops the test when v is nil.
func NotNil(t testing.TB, v any, msgAndArgs ...any) {
	t.Helper()
	if !assert.NotNil(t, v, msgAndArgs...) {
		t.FailNow()
	}
}
