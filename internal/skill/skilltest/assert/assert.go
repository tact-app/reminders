// Package assert holds the few test assertions the skill tests use, so that
// they read like the tests of the tools that share internal/skill without
// adding a test dependency to the module. Each one reports a failure and
// returns whether it held; package require stops the test instead.
package assert

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func fail(t testing.TB, failure string, msgAndArgs []any) bool {
	t.Helper()
	if msg := message(msgAndArgs); msg != "" {
		failure += "\n\tmessage: " + msg
	}
	t.Error(failure)
	return false
}

func message(msgAndArgs []any) string {
	switch {
	case len(msgAndArgs) == 0:
		return ""
	case len(msgAndArgs) == 1:
		return fmt.Sprint(msgAndArgs[0])
	}
	if format, ok := msgAndArgs[0].(string); ok {
		return fmt.Sprintf(format, msgAndArgs[1:]...)
	}
	return fmt.Sprint(msgAndArgs...)
}

func equal(expected, actual any) bool {
	if e, ok := expected.([]byte); ok {
		a, ok := actual.([]byte)
		return ok && bytes.Equal(e, a)
	}
	return reflect.DeepEqual(expected, actual)
}

func isEmpty(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		return rv.Len() == 0
	case reflect.Pointer:
		return rv.IsNil() || isEmpty(rv.Elem().Interface())
	default:
		return rv.IsZero()
	}
}

func isNil(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return rv.IsNil()
	default:
		return false
	}
}

// includes reports whether a string holds a substring, a slice or an array
// an element, or a map a key.
func includes(list, element any) (found, ok bool) {
	if s, isString := list.(string); isString {
		sub, isString := element.(string)
		return isString && strings.Contains(s, sub), isString
	}
	rv := reflect.ValueOf(list)
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		for i := 0; i < rv.Len(); i++ {
			if equal(rv.Index(i).Interface(), element) {
				return true, true
			}
		}
		return false, true
	case reflect.Map:
		for _, key := range rv.MapKeys() {
			if equal(key.Interface(), element) {
				return true, true
			}
		}
		return false, true
	default:
		return false, false
	}
}

// Equal checks that the values are deeply equal.
func Equal(t testing.TB, expected, actual any, msgAndArgs ...any) bool {
	t.Helper()
	if equal(expected, actual) {
		return true
	}
	return fail(t, fmt.Sprintf("not equal:\n\texpected: %#v\n\tactual  : %#v", expected, actual), msgAndArgs)
}

// NotEqual checks that the values differ.
func NotEqual(t testing.TB, expected, actual any, msgAndArgs ...any) bool {
	t.Helper()
	if !equal(expected, actual) {
		return true
	}
	return fail(t, fmt.Sprintf("should not be %#v", actual), msgAndArgs)
}

// Zero checks that v is the zero value of its type.
func Zero(t testing.TB, v any, msgAndArgs ...any) bool {
	t.Helper()
	if v == nil || reflect.ValueOf(v).IsZero() {
		return true
	}
	return fail(t, fmt.Sprintf("should be zero, is %#v", v), msgAndArgs)
}

// Empty checks that v is nil, zero or has no elements.
func Empty(t testing.TB, v any, msgAndArgs ...any) bool {
	t.Helper()
	if isEmpty(v) {
		return true
	}
	return fail(t, fmt.Sprintf("should be empty, is %#v", v), msgAndArgs)
}

// NotEmpty checks that v is neither nil, zero nor without elements.
func NotEmpty(t testing.TB, v any, msgAndArgs ...any) bool {
	t.Helper()
	if !isEmpty(v) {
		return true
	}
	return fail(t, fmt.Sprintf("should not be empty, is %#v", v), msgAndArgs)
}

// NotNil checks that v is not nil.
func NotNil(t testing.TB, v any, msgAndArgs ...any) bool {
	t.Helper()
	if !isNil(v) {
		return true
	}
	return fail(t, "should not be nil", msgAndArgs)
}

// Len checks the number of elements of v.
func Len(t testing.TB, v any, length int, msgAndArgs ...any) bool {
	t.Helper()
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Array, reflect.Chan, reflect.Map, reflect.Slice, reflect.String:
		if rv.Len() == length {
			return true
		}
		return fail(t, fmt.Sprintf("should have %d elements, has %d: %#v", length, rv.Len(), v), msgAndArgs)
	default:
		return fail(t, fmt.Sprintf("%#v has no length", v), msgAndArgs)
	}
}

// True checks that value holds.
func True(t testing.TB, value bool, msgAndArgs ...any) bool {
	t.Helper()
	if value {
		return true
	}
	return fail(t, "should be true", msgAndArgs)
}

// False checks that value does not hold.
func False(t testing.TB, value bool, msgAndArgs ...any) bool {
	t.Helper()
	if !value {
		return true
	}
	return fail(t, "should be false", msgAndArgs)
}

// Contains checks that a string holds a substring, a slice or an array an
// element, or a map a key.
func Contains(t testing.TB, list, element any, msgAndArgs ...any) bool {
	t.Helper()
	found, ok := includes(list, element)
	switch {
	case !ok:
		return fail(t, fmt.Sprintf("%#v cannot hold %#v", list, element), msgAndArgs)
	case !found:
		return fail(t, fmt.Sprintf("%#v does not contain %#v", list, element), msgAndArgs)
	}
	return true
}

// NotContains checks the opposite of Contains.
func NotContains(t testing.TB, list, element any, msgAndArgs ...any) bool {
	t.Helper()
	found, ok := includes(list, element)
	switch {
	case !ok:
		return fail(t, fmt.Sprintf("%#v cannot hold %#v", list, element), msgAndArgs)
	case found:
		return fail(t, fmt.Sprintf("%#v should not contain %#v", list, element), msgAndArgs)
	}
	return true
}

// ElementsMatch checks that two lists hold the same elements in any order.
func ElementsMatch(t testing.TB, listA, listB any, msgAndArgs ...any) bool {
	t.Helper()
	a, b := reflect.ValueOf(listA), reflect.ValueOf(listB)
	if isEmpty(listA) && isEmpty(listB) {
		return true
	}
	if a.Kind() != reflect.Slice && a.Kind() != reflect.Array || b.Kind() != reflect.Slice && b.Kind() != reflect.Array {
		return fail(t, fmt.Sprintf("%#v and %#v must be lists", listA, listB), msgAndArgs)
	}
	used := make([]bool, b.Len())
	for i := 0; i < a.Len(); i++ {
		matched := false
		for j := 0; j < b.Len(); j++ {
			if !used[j] && equal(a.Index(i).Interface(), b.Index(j).Interface()) {
				used[j], matched = true, true
				break
			}
		}
		if !matched {
			return fail(t, fmt.Sprintf("elements differ:\n\t%#v\n\t%#v", listA, listB), msgAndArgs)
		}
	}
	for _, u := range used {
		if !u {
			return fail(t, fmt.Sprintf("elements differ:\n\t%#v\n\t%#v", listA, listB), msgAndArgs)
		}
	}
	return true
}

// Regexp checks that str matches rx, a string or a *regexp.Regexp.
func Regexp(t testing.TB, rx any, str string, msgAndArgs ...any) bool {
	t.Helper()
	re, ok := rx.(*regexp.Regexp)
	if !ok {
		re = regexp.MustCompile(fmt.Sprint(rx))
	}
	if re.MatchString(str) {
		return true
	}
	return fail(t, fmt.Sprintf("%q does not match %q", str, re), msgAndArgs)
}

// NoError checks that err is nil.
func NoError(t testing.TB, err error, msgAndArgs ...any) bool {
	t.Helper()
	if err == nil {
		return true
	}
	return fail(t, fmt.Sprintf("unexpected error: %v", err), msgAndArgs)
}

// Error checks that err is not nil.
func Error(t testing.TB, err error, msgAndArgs ...any) bool {
	t.Helper()
	if err != nil {
		return true
	}
	return fail(t, "an error is expected", msgAndArgs)
}

// ErrorContains checks that err is not nil and its message holds contains.
func ErrorContains(t testing.TB, err error, contains string, msgAndArgs ...any) bool {
	t.Helper()
	switch {
	case err == nil:
		return fail(t, fmt.Sprintf("an error containing %q is expected", contains), msgAndArgs)
	case !strings.Contains(err.Error(), contains):
		return fail(t, fmt.Sprintf("error %q does not contain %q", err, contains), msgAndArgs)
	}
	return true
}

// FileExists checks that path is a file.
func FileExists(t testing.TB, path string, msgAndArgs ...any) bool {
	t.Helper()
	info, err := os.Lstat(path)
	switch {
	case err != nil:
		return fail(t, fmt.Sprintf("no file %s: %v", path, err), msgAndArgs)
	case info.IsDir():
		return fail(t, fmt.Sprintf("%s is a directory", path), msgAndArgs)
	}
	return true
}

// NoDirExists checks that path is not a directory.
func NoDirExists(t testing.TB, path string, msgAndArgs ...any) bool {
	t.Helper()
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return true
	case err == nil && info.IsDir():
		return fail(t, fmt.Sprintf("directory %s should not exist", path), msgAndArgs)
	}
	return true
}
