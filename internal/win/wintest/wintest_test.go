//go:build windows

package wintest

import (
	"errors"
	"fmt"
	"testing"

	"github.com/megascan/gpui-go/internal/win/com"
)

func TestIsNotImpl(t *testing.T) {
	if !IsNotImpl(com.E_NOTIMPL) {
		t.Fatal("IsNotImpl(com.E_NOTIMPL) = false, want true")
	}
	if !IsNotImpl(fmt.Errorf("wrapped: %w", com.E_NOTIMPL)) {
		t.Fatal("IsNotImpl(wrapped com.E_NOTIMPL) = false, want true")
	}
	if IsNotImpl(com.E_FAIL) {
		t.Fatal("IsNotImpl(com.E_FAIL) = true, want false")
	}
	if IsNotImpl(errors.New("other error")) {
		t.Fatal("IsNotImpl(other) = true, want false")
	}
	if IsNotImpl(nil) {
		t.Fatal("IsNotImpl(nil) = true, want false")
	}
}

func TestIsWine_Consistent(t *testing.T) {
	first := IsWine()
	second := IsWine()
	if first != second {
		t.Fatalf("IsWine() changed between calls: %v vs %v", first, second)
	}
}
